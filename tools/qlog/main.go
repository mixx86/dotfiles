// qlog -- decodes QEMU AArch64 exception logs (-d int,guest_errors) and ESR values.
//
//	qlog qemu.log                    timeline + summary
//	qlog -elf hemitheos.elf qemu.log with symbols for PC/ELR
//	qlog -esr 0x93c08007             explain a single ESR
//	qemu ... -D /dev/stdout | qlog   from a pipe
//
// Build: go build -o ~/.local/bin/qlog main.go
package main

import (
	"bufio"
	"debug/elf"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// --- colors (phosphor) ------------------------------------------------------

var useColor = true

func paint(code, s string) string {
	if !useColor {
		return s
	}
	return "\033[38;2;" + code + "m" + s + "\033[0m"
}

func dim(s string) string    { return paint("80;80;80", s) }
func gray(s string) string   { return paint("112;112;112", s) }
func fg(s string) string     { return paint("208;208;208", s) }
func red(s string) string    { return paint("208;112;112", s) }
func green(s string) string  { return paint("168;192;128", s) }
func yellow(s string) string { return paint("208;160;112", s) }
func blue(s string) string   { return paint("128;160;176", s) }

func bold(s string) string {
	if !useColor {
		return s
	}
	return "\033[1m" + s + "\033[22m"
}

// --- bit helpers ------------------------------------------------------------

func bits(v uint64, hi, lo uint) uint64 { return (v >> lo) & ((1 << (hi - lo + 1)) - 1) }
func bit(v uint64, n uint) bool         { return v>>n&1 == 1 }

// --- ESR --------------------------------------------------------------------

type ecInfo struct{ short, desc string }

var ecTable = map[uint64]ecInfo{
	0x00: {"UNKNOWN", "unknown reason (often an UNDEFINED instruction)"},
	0x01: {"WFx", "trapped WFI/WFE"},
	0x03: {"CP15_32", "trapped MCR/MRC on CP15 (AArch32)"},
	0x04: {"CP15_64", "trapped MCRR/MRRC on CP15 (AArch32)"},
	0x05: {"CP14_MR", "trapped MCR/MRC on CP14 (AArch32)"},
	0x06: {"CP14_LS", "trapped LDC/STC on CP14 (AArch32)"},
	0x07: {"FP_ASIMD", "access to SVE/SIMD/FP trapped (CPACR/CPTR)"},
	0x08: {"CP10_ID", "trapped VMRS on ID registers (AArch32)"},
	0x09: {"PAC", "pointer authentication instruction trapped"},
	0x0a: {"LS64", "trapped LD64B/ST64B"},
	0x0c: {"CP14_64", "trapped MRRC on CP14 (AArch32)"},
	0x0d: {"BTI", "branch target exception"},
	0x0e: {"ILL", "illegal execution state (PSTATE.IL set, bad ERET?)"},
	0x11: {"SVC32", "SVC from AArch32"},
	0x12: {"HVC32", "HVC from AArch32"},
	0x13: {"SMC32", "SMC from AArch32"},
	0x15: {"SVC64", "SVC from AArch64"},
	0x16: {"HVC64", "HVC from AArch64"},
	0x17: {"SMC64", "SMC from AArch64"},
	0x18: {"SYS64", "trapped MSR/MRS or system instruction"},
	0x19: {"SVE", "access to SVE trapped"},
	0x1a: {"ERET", "trapped ERET/ERETAA/ERETAB (nested virt)"},
	0x1c: {"FPAC", "pointer authentication failure"},
	0x1d: {"SME", "access to SME trapped"},
	0x20: {"IABT_LOW", "instruction abort from a lower EL"},
	0x21: {"IABT_CUR", "instruction abort from the same EL"},
	0x22: {"PC_ALIGN", "PC alignment fault"},
	0x24: {"DABT_LOW", "data abort from a lower EL"},
	0x25: {"DABT_CUR", "data abort from the same EL"},
	0x26: {"SP_ALIGN", "SP alignment fault"},
	0x27: {"MOPS", "memory copy/set (MOPS) exception"},
	0x28: {"FP32", "floating point exception (AArch32)"},
	0x2c: {"FP64", "floating point exception (AArch64)"},
	0x2d: {"GCS", "guarded control stack exception"},
	0x2f: {"SERROR", "SError interrupt (asynchronous abort)"},
	0x30: {"BRKPT_LOW", "hardware breakpoint from a lower EL"},
	0x31: {"BRKPT_CUR", "hardware breakpoint from the same EL"},
	0x32: {"SSTEP_LOW", "software step from a lower EL"},
	0x33: {"SSTEP_CUR", "software step from the same EL"},
	0x34: {"WATCHPT_LOW", "watchpoint from a lower EL"},
	0x35: {"WATCHPT_CUR", "watchpoint from the same EL"},
	0x38: {"BKPT32", "BKPT instruction (AArch32)"},
	0x3a: {"VECTOR32", "vector catch (AArch32)"},
	0x3c: {"BRK64", "BRK instruction (AArch64)"},
}

func fsc(code uint64) string {
	lvl := func() string { return fmt.Sprintf("level %d", code&3) }
	switch code >> 2 {
	case 0b0000:
		return "address size fault, " + lvl()
	case 0b0001:
		return "translation fault, " + lvl()
	case 0b0010:
		return "access flag fault, " + lvl()
	case 0b0011:
		return "permission fault, " + lvl()
	case 0b0101:
		return "synchronous external abort on table walk, " + lvl()
	case 0b0111:
		return "parity/ECC error on table walk, " + lvl()
	}
	switch code {
	case 0x10:
		return "synchronous external abort (not on table walk)"
	case 0x11:
		return "synchronous tag check fault (MTE)"
	case 0x13:
		return "synchronous external abort on table walk, level -1"
	case 0x18:
		return "parity/ECC error on memory access"
	case 0x1b:
		return "parity/ECC error on table walk, level -1"
	case 0x21:
		return "alignment fault"
	case 0x23:
		return "granule protection fault on table walk, level -1"
	case 0x29:
		return "address size fault, level -1"
	case 0x2b:
		return "translation fault, level -1"
	case 0x30:
		return "TLB conflict abort"
	case 0x31:
		return "unsupported atomic hardware update"
	case 0x34:
		return "IMPLEMENTATION DEFINED (lockdown)"
	case 0x35:
		return "IMPLEMENTATION DEFINED (unsupported exclusive/atomic)"
	}
	return fmt.Sprintf("fault status 0x%02x (reserved/unknown)", code)
}

type sysreg struct{ op0, op1, crn, crm, op2 uint64 }

var sysregs = map[sysreg]string{
	{3, 0, 0, 0, 0}: "MIDR_EL1", {3, 0, 0, 0, 5}: "MPIDR_EL1", {3, 0, 0, 0, 6}: "REVIDR_EL1",
	{3, 0, 0, 4, 0}: "ID_AA64PFR0_EL1", {3, 0, 0, 4, 1}: "ID_AA64PFR1_EL1", {3, 0, 0, 4, 4}: "ID_AA64ZFR0_EL1",
	{3, 0, 0, 5, 0}: "ID_AA64DFR0_EL1", {3, 0, 0, 5, 1}: "ID_AA64DFR1_EL1",
	{3, 0, 0, 6, 0}: "ID_AA64ISAR0_EL1", {3, 0, 0, 6, 1}: "ID_AA64ISAR1_EL1", {3, 0, 0, 6, 2}: "ID_AA64ISAR2_EL1",
	{3, 0, 0, 7, 0}: "ID_AA64MMFR0_EL1", {3, 0, 0, 7, 1}: "ID_AA64MMFR1_EL1", {3, 0, 0, 7, 2}: "ID_AA64MMFR2_EL1",
	{3, 0, 1, 0, 0}: "SCTLR_EL1", {3, 0, 1, 0, 1}: "ACTLR_EL1", {3, 0, 1, 0, 2}: "CPACR_EL1",
	{3, 0, 2, 0, 0}: "TTBR0_EL1", {3, 0, 2, 0, 1}: "TTBR1_EL1", {3, 0, 2, 0, 2}: "TCR_EL1",
	{3, 0, 4, 0, 0}: "SPSR_EL1", {3, 0, 4, 0, 1}: "ELR_EL1", {3, 0, 4, 1, 0}: "SP_EL0",
	{3, 0, 4, 6, 0}: "ICC_PMR_EL1",
	{3, 0, 5, 1, 0}: "AFSR0_EL1", {3, 0, 5, 1, 1}: "AFSR1_EL1", {3, 0, 5, 2, 0}: "ESR_EL1",
	{3, 0, 6, 0, 0}: "FAR_EL1", {3, 0, 7, 4, 0}: "PAR_EL1",
	{3, 0, 10, 2, 0}: "MAIR_EL1", {3, 0, 10, 3, 0}: "AMAIR_EL1",
	{3, 0, 12, 0, 0}: "VBAR_EL1", {3, 0, 12, 1, 0}: "ISR_EL1",
	{3, 0, 12, 8, 0}: "ICC_IAR0_EL1", {3, 0, 12, 8, 1}: "ICC_EOIR0_EL1", {3, 0, 12, 8, 2}: "ICC_HPPIR0_EL1", {3, 0, 12, 8, 3}: "ICC_BPR0_EL1",
	{3, 0, 12, 11, 1}: "ICC_DIR_EL1", {3, 0, 12, 11, 3}: "ICC_RPR_EL1", {3, 0, 12, 11, 5}: "ICC_SGI1R_EL1",
	{3, 0, 12, 11, 6}: "ICC_ASGI1R_EL1", {3, 0, 12, 11, 7}: "ICC_SGI0R_EL1",
	{3, 0, 12, 12, 0}: "ICC_IAR1_EL1", {3, 0, 12, 12, 1}: "ICC_EOIR1_EL1", {3, 0, 12, 12, 2}: "ICC_HPPIR1_EL1",
	{3, 0, 12, 12, 3}: "ICC_BPR1_EL1", {3, 0, 12, 12, 4}: "ICC_CTLR_EL1", {3, 0, 12, 12, 5}: "ICC_SRE_EL1",
	{3, 0, 12, 12, 6}: "ICC_IGRPEN0_EL1", {3, 0, 12, 12, 7}: "ICC_IGRPEN1_EL1",
	{3, 0, 13, 0, 1}: "CONTEXTIDR_EL1", {3, 0, 13, 0, 4}: "TPIDR_EL1",
	{3, 0, 14, 1, 0}: "CNTKCTL_EL1",
	{3, 1, 0, 0, 0}:  "CCSIDR_EL1", {3, 1, 0, 0, 1}: "CLIDR_EL1", {3, 2, 0, 0, 0}: "CSSELR_EL1",
	{3, 3, 0, 0, 1}: "CTR_EL0", {3, 3, 0, 0, 7}: "DCZID_EL0",
	{3, 3, 9, 12, 0}: "PMCR_EL0", {3, 3, 9, 12, 1}: "PMCNTENSET_EL0", {3, 3, 9, 13, 0}: "PMCCNTR_EL0", {3, 3, 9, 14, 0}: "PMUSERENR_EL0",
	{3, 3, 13, 0, 2}: "TPIDR_EL0", {3, 3, 13, 0, 3}: "TPIDRRO_EL0",
	{3, 3, 14, 0, 0}: "CNTFRQ_EL0", {3, 3, 14, 0, 1}: "CNTPCT_EL0", {3, 3, 14, 0, 2}: "CNTVCT_EL0",
	{3, 3, 14, 2, 0}: "CNTP_TVAL_EL0", {3, 3, 14, 2, 1}: "CNTP_CTL_EL0", {3, 3, 14, 2, 2}: "CNTP_CVAL_EL0",
	{3, 3, 14, 3, 0}: "CNTV_TVAL_EL0", {3, 3, 14, 3, 1}: "CNTV_CTL_EL0", {3, 3, 14, 3, 2}: "CNTV_CVAL_EL0",
	{2, 0, 0, 2, 2}: "MDSCR_EL1", {2, 0, 1, 0, 4}: "OSLAR_EL1", {2, 0, 1, 1, 4}: "OSLSR_EL1", {2, 0, 1, 3, 4}: "OSDLR_EL1",
	{2, 3, 0, 1, 0}: "MDCCSR_EL0", {2, 3, 0, 4, 0}: "DBGDTR_EL0", {2, 3, 0, 5, 0}: "DBGDTRRX_EL0",
	// system instructions (op0 = 1)
	{1, 0, 7, 1, 0}: "IC IALLUIS", {1, 0, 7, 5, 0}: "IC IALLU", {1, 3, 7, 5, 1}: "IC IVAU",
	{1, 0, 7, 6, 1}: "DC IVAC", {1, 0, 7, 6, 2}: "DC ISW", {1, 0, 7, 10, 2}: "DC CSW", {1, 0, 7, 14, 2}: "DC CISW",
	{1, 3, 7, 4, 1}: "DC ZVA", {1, 3, 7, 10, 1}: "DC CVAC", {1, 3, 7, 11, 1}: "DC CVAU", {1, 3, 7, 14, 1}: "DC CIVAC",
	{1, 0, 7, 8, 0}: "AT S1E1R", {1, 0, 7, 8, 1}: "AT S1E1W",
	{1, 0, 8, 3, 0}: "TLBI VMALLE1IS", {1, 0, 8, 3, 1}: "TLBI VAE1IS", {1, 0, 8, 3, 2}: "TLBI ASIDE1IS",
	{1, 0, 8, 7, 0}: "TLBI VMALLE1", {1, 0, 8, 7, 1}: "TLBI VAE1", {1, 0, 8, 7, 2}: "TLBI ASIDE1",
}

type explained struct {
	ec      uint64
	summary string   // one line
	details []string // extra lines
	hints   []string // what to do about it
}

func reg(n uint64, sf bool) string {
	if n == 31 {
		return "xzr"
	}
	if sf {
		return fmt.Sprintf("x%d", n)
	}
	return fmt.Sprintf("w%d", n)
}

// explainESR turns an ESR into human text. far is optional (0 = unknown).
func explainESR(esr uint64, far uint64, haveFar bool, fromEL, toEL int) explained {
	ec := bits(esr, 31, 26)
	il := bit(esr, 25)
	iss := bits(esr, 24, 0)
	e := explained{ec: ec}
	info, ok := ecTable[ec]
	if !ok {
		info = ecInfo{"EC?", fmt.Sprintf("reserved/unknown exception class 0x%02x", ec)}
	}
	e.summary = info.desc
	ilen := "32-bit instruction"
	if !il {
		ilen = "16-bit instruction (T32)"
	}

	switch ec {
	case 0x00:
		e.hints = append(e.hints, "look at the instruction at ELR: UNDEFINED, or a feature disabled by HCR/CPTR/SCTLR")
	case 0x01:
		kind := []string{"WFI", "WFE", "WFIT", "WFET"}[bits(iss, 1, 0)]
		e.summary = "trapped " + kind + " (HCR_EL2.TWI/TWE)"
		e.hints = append(e.hints, "normal for a vCPU going idle: deschedule it and resume at ELR+4")
	case 0x07:
		e.hints = append(e.hints, "guest touched FP/SIMD with CPTR_EL2.TFP or CPACR.FPEN trapping: lazy-restore FP state or enable it")
	case 0x15, 0x16, 0x17:
		imm := bits(iss, 15, 0)
		name := map[uint64]string{0x15: "SVC", 0x16: "HVC", 0x17: "SMC"}[ec]
		e.summary = fmt.Sprintf("%s #0x%x from AArch64", name, imm)
		if ec == 0x16 || ec == 0x17 {
			e.hints = append(e.hints, "function id is in x0 (SMCCC): 0x84000000/0xc4000000 = PSCI, 0x80000000 = SMCCC_VERSION")
		}
		if ec == 0x15 || ec == 0x16 {
			e.hints = append(e.hints, "ELR already points to the NEXT instruction: return with plain ERET, do not add 4")
		}
		if ec == 0x17 {
			e.hints = append(e.hints, "SMC trapped to EL2 means HCR_EL2.TSC=1; preferred return is the SMC itself, so advance ELR by 4")
		}
	case 0x18:
		r := sysreg{bits(iss, 21, 20), bits(iss, 16, 14), bits(iss, 13, 10), bits(iss, 4, 1), bits(iss, 19, 17)}
		rt := bits(iss, 9, 5)
		read := bit(iss, 0)
		name, known := sysregs[r]
		if !known {
			name = fmt.Sprintf("S%d_%d_C%d_C%d_%d", r.op0, r.op1, r.crn, r.crm, r.op2)
		}
		switch {
		case r.op0 == 1:
			e.summary = fmt.Sprintf("trapped system instruction: %s, %s", name, reg(rt, true))
		case read:
			e.summary = fmt.Sprintf("trapped MRS %s, %s", reg(rt, true), name)
		default:
			e.summary = fmt.Sprintf("trapped MSR %s, %s", name, reg(rt, true))
		}
		e.details = append(e.details, fmt.Sprintf("op0=%d op1=%d CRn=%d CRm=%d op2=%d Rt=%d dir=%s",
			r.op0, r.op1, r.crn, r.crm, r.op2, rt, map[bool]string{true: "read", false: "write"}[read]))
		switch {
		case strings.HasPrefix(name, "ICC_"):
			e.hints = append(e.hints, "GICv3 CPU interface access: check ICH_HCR_EL2 / ICC_SRE_EL2 trap bits or emulate it")
		case strings.HasPrefix(name, "ID_") || name == "MIDR_EL1" || name == "MPIDR_EL1":
			e.hints = append(e.hints, "ID register trap (HCR_EL2.TID*): return the sanitized value the vCPU should see")
		case strings.HasPrefix(name, "CNT"):
			e.hints = append(e.hints, "timer access trapped: check CNTHCTL_EL2 (EL1PCTEN/EL1PCEN)")
		case strings.HasPrefix(name, "DC ") || strings.HasPrefix(name, "IC ") || strings.HasPrefix(name, "TLBI"):
			e.hints = append(e.hints, "cache/TLB maintenance trapped: HCR_EL2.TSW/TPCP/TPU/TTLB")
		default:
			e.hints = append(e.hints, "emulate the access, write the result to Rt if it is a read, then ELR += 4")
		}
	case 0x20, 0x21:
		ifsc := bits(iss, 5, 0)
		e.summary = info.desc + ": " + fsc(ifsc)
		if bit(iss, 7) {
			e.details = append(e.details, "S1PTW: fault on the stage-2 translation of a stage-1 table walk")
		}
		if bit(iss, 9) {
			e.details = append(e.details, "EA: external abort")
		}
		if haveFar {
			e.details = append(e.details, fmt.Sprintf("fetch from VA 0x%x", far))
		}
		if ec == 0x20 && toEL == 2 {
			e.hints = append(e.hints, "stage-2 fault on instruction fetch: guest code IPA not mapped executable (check XN in stage-2 PTE); IPA page is in HPFAR_EL2")
		}
		if ec == 0x21 {
			e.hints = append(e.hints, "your own code jumped somewhere unmapped: check the branch target / return address / vector base")
		}
	case 0x22:
		e.hints = append(e.hints, "branch to a misaligned address: usually a corrupted LR or function pointer")
	case 0x24, 0x25:
		dfsc := bits(iss, 5, 0)
		wnr := bit(iss, 6)
		op := map[bool]string{true: "write", false: "read"}[wnr]
		e.summary = info.desc + ": " + fsc(dfsc)
		if bit(iss, 24) { // ISV
			sas := []string{"8-bit", "16-bit", "32-bit", "64-bit"}[bits(iss, 23, 22)]
			sf := bit(iss, 15)
			rt := bits(iss, 20, 16)
			dir := "from"
			if !wnr {
				dir = "into"
			}
			ext := ""
			if bit(iss, 21) {
				ext = ", sign-extended"
			}
			if bit(iss, 14) {
				ext += ", acquire/release"
			}
			e.details = append(e.details, fmt.Sprintf("%s %s %s %s%s (syndrome valid, %s)", op, sas, dir, reg(rt, sf), ext, ilen))
		} else {
			e.details = append(e.details, op+" (ISV=0: no access syndrome; LDP/STP, writeback or SIMD access)")
		}
		if bit(iss, 7) {
			e.details = append(e.details, "S1PTW: the stage-1 table walk itself hit a stage-2 fault")
		}
		if bit(iss, 8) {
			e.details = append(e.details, "CM: caused by a cache maintenance instruction")
		}
		if bit(iss, 9) {
			e.details = append(e.details, "EA: external abort")
		}
		if bit(iss, 10) {
			e.details = append(e.details, "FnV: FAR is NOT valid")
			haveFar = false
		}
		if haveFar {
			e.details = append(e.details, fmt.Sprintf("address (VA) 0x%x%s", far, mmioName(far)))
		}
		switch {
		case ec == 0x24 && toEL == 2 && bit(iss, 7):
			e.hints = append(e.hints, "guest page tables live in IPA space not mapped in stage 2: map the guest's RAM fully")
		case ec == 0x24 && toEL == 2 && dfsc>>2 == 1:
			if bit(iss, 24) {
				e.hints = append(e.hints, "stage-2 translation fault with a valid syndrome: classic emulated-MMIO exit. Emulate using SRT/SAS/WnR, then ELR += 4")
			} else {
				e.hints = append(e.hints, "stage-2 translation fault without syndrome: you must fetch and decode the instruction at ELR to emulate it")
			}
			e.hints = append(e.hints, "FAR is the guest VA; the faulting IPA page is HPFAR_EL2.FIPA<<8 | FAR[11:0] (QEMU does not log HPFAR). With the guest MMU off, VA == IPA")
		case ec == 0x24 && toEL == 2 && dfsc>>2 == 3:
			e.hints = append(e.hints, "stage-2 permission fault: page mapped but S2AP/XN forbids it (read-only for dirty tracking? device memory?)")
		case ec == 0x25 && dfsc>>2 == 1:
			e.hints = append(e.hints, "your own code accessed an unmapped VA: check your page tables (TTBR0/1_EL"+strconv.Itoa(toEL)+") or a NULL/garbage pointer")
		case dfsc == 0x21:
			e.hints = append(e.hints, "alignment fault: SCTLR.A=1, or an unaligned access to Device memory (MMU off means everything is Device-nGnRnE)")
		case dfsc>>2 == 2:
			e.hints = append(e.hints, "access flag fault: set AF in the descriptor (or enable hardware AF with TCR.HA)")
		case dfsc>>2 == 0:
			e.hints = append(e.hints, "address size fault: address (or a table address) exceeds the PA/IPA size (TCR.IPS / VTCR_EL2.PS, ID_AA64MMFR0.PARange). With the MMU off any VA above the PA size faults like this")
		}
	case 0x26:
		e.hints = append(e.hints, "SP not 16-byte aligned while SCTLR.SA=1: check stack setup / pushes")
	case 0x2f:
		if bit(iss, 24) {
			e.details = append(e.details, "IDS: IMPLEMENTATION DEFINED syndrome")
		} else {
			aet := []string{"uncontainable", "unrecoverable", "restartable", "recoverable", "?", "?", "corrected", "?"}[bits(iss, 12, 10)]
			e.details = append(e.details, "AET: "+aet+", "+fsc(bits(iss, 5, 0)))
		}
		e.hints = append(e.hints, "asynchronous: ELR is NOT the faulting instruction. Usually a bus error on a bad physical/MMIO address")
	case 0x3c:
		e.summary = fmt.Sprintf("BRK #0x%x", bits(iss, 15, 0))
		if bits(iss, 15, 0) == 0x800 {
			e.hints = append(e.hints, "BRK #0x800 is what Rust/LLVM emit for a panic/abort trap (core::intrinsics::abort, unreachable)")
		} else if bits(iss, 15, 0) == 0x3e8 {
			e.hints = append(e.hints, "BRK #0x3e8 (1000) is the default trap for Rust overflow/bounds checks in some setups")
		}
	}
	if fromEL >= 0 && fromEL == toEL && ec != 0x15 && ec != 0x3c && ec != 0x2f && e.ec != 0x01 {
		if len(e.hints) == 0 {
			e.hints = append(e.hints, "exception taken at the same EL: this is a bug in code running at EL"+strconv.Itoa(toEL))
		}
	}
	return e
}

// --- QEMU virt memory map ---------------------------------------------------

type region struct {
	base, size uint64
	name       string
	regs       map[uint64]string
}

var pl011 = map[uint64]string{0x00: "UARTDR", 0x04: "UARTRSR", 0x18: "UARTFR", 0x20: "UARTILPR", 0x24: "UARTIBRD",
	0x28: "UARTFBRD", 0x2c: "UARTLCR_H", 0x30: "UARTCR", 0x34: "UARTIFLS", 0x38: "UARTIMSC", 0x3c: "UARTRIS",
	0x40: "UARTMIS", 0x44: "UARTICR", 0x48: "UARTDMACR", 0xfe0: "UARTPeriphID0"}

var gicd = map[uint64]string{0x000: "GICD_CTLR", 0x004: "GICD_TYPER", 0x008: "GICD_IIDR", 0x010: "GICD_STATUSR",
	0x040: "GICD_SETSPI_NSR", 0x048: "GICD_CLRSPI_NSR", 0xf00: "GICD_SGIR", 0xffe8: "GICD_PIDR2"}

var gicdRanges = []struct {
	lo, hi uint64
	name   string
}{
	{0x080, 0x100, "GICD_IGROUPR"}, {0x100, 0x180, "GICD_ISENABLER"}, {0x180, 0x200, "GICD_ICENABLER"},
	{0x200, 0x280, "GICD_ISPENDR"}, {0x280, 0x300, "GICD_ICPENDR"}, {0x300, 0x380, "GICD_ISACTIVER"},
	{0x380, 0x400, "GICD_ICACTIVER"}, {0x400, 0x800, "GICD_IPRIORITYR"}, {0x800, 0xc00, "GICD_ITARGETSR"},
	{0xc00, 0xd00, "GICD_ICFGR"}, {0xd00, 0xe00, "GICD_IGRPMODR"}, {0x6000, 0x8000, "GICD_IROUTER"},
}

var virtMap = []region{
	{0x00000000, 0x08000000, "flash", nil},
	{0x08000000, 0x00010000, "GIC distributor", gicd},
	{0x08010000, 0x00010000, "GICv2 CPU interface", nil},
	{0x08020000, 0x00001000, "GICv2m", nil},
	{0x08030000, 0x00010000, "GIC hyp interface", nil},
	{0x08040000, 0x00010000, "GIC vCPU interface", nil},
	{0x08080000, 0x00020000, "GICv3 ITS", nil},
	{0x080a0000, 0x00f60000, "GICv3 redistributors", nil},
	{0x09000000, 0x00001000, "PL011 UART0", pl011},
	{0x09010000, 0x00001000, "PL031 RTC", nil},
	{0x09020000, 0x00000018, "fw_cfg", nil},
	{0x09030000, 0x00001000, "PL061 GPIO", nil},
	{0x09040000, 0x00001000, "secure UART", pl011},
	{0x09050000, 0x00020000, "SMMUv3", nil},
	{0x090a0000, 0x00010000, "pvtime", nil},
	{0x0a000000, 0x00004000, "virtio-mmio", nil},
	{0x0c000000, 0x02000000, "platform bus", nil},
	{0x0e000000, 0x01000000, "secure RAM", nil},
	{0x10000000, 0x2eff0000, "PCIe MMIO", nil},
	{0x3eff0000, 0x00010000, "PCIe PIO", nil},
	{0x3f000000, 0x01000000, "PCIe ECAM", nil},
	{0x40000000, 1 << 40, "RAM", nil},
}

var useVirtMap = true

func mmioName(a uint64) string {
	if !useVirtMap {
		return ""
	}
	for _, r := range virtMap {
		if a < r.base || a >= r.base+r.size {
			continue
		}
		off := a - r.base
		s := fmt.Sprintf(" -> %s +0x%x", r.name, off)
		if r.name == "virtio-mmio" {
			s = fmt.Sprintf(" -> virtio-mmio transport %d +0x%x", off/0x200, off%0x200)
		}
		if n, ok := r.regs[off]; ok {
			s += " (" + n + ")"
		} else if r.name == "GIC distributor" {
			for _, g := range gicdRanges {
				if off >= g.lo && off < g.hi {
					s += fmt.Sprintf(" (%s%d)", g.name, (off-g.lo)/4)
				}
			}
		} else if r.name == "GICv3 redistributors" {
			cpu, roff := off/0x20000, off%0x20000
			frame := "RD"
			if roff >= 0x10000 {
				frame, roff = "SGI", roff-0x10000
			}
			s += fmt.Sprintf(" (cpu%d %s_base+0x%x)", cpu, frame, roff)
		}
		return s
	}
	return ""
}

// --- PSTATE / vectors -------------------------------------------------------

func pstate(p uint64) string {
	m := bits(p, 4, 0)
	mode := map[uint64]string{0b00000: "EL0t", 0b00100: "EL1t", 0b00101: "EL1h", 0b01000: "EL2t",
		0b01001: "EL2h", 0b01100: "EL3t", 0b01101: "EL3h"}[m]
	if bit(p, 4) {
		mode = "AArch32"
	}
	if mode == "" {
		mode = fmt.Sprintf("M=0x%x", m)
	}
	flags := ""
	for i, c := range "NZCV" {
		if bit(p, uint(31-i)) {
			flags += string(c)
		} else {
			flags += "-"
		}
	}
	daif := ""
	for i, c := range "DAIF" {
		if bit(p, uint(9-i)) {
			daif += string(c)
		} else {
			daif += "-"
		}
	}
	extra := ""
	if bit(p, 21) {
		extra += " SS"
	}
	if bit(p, 20) {
		extra += " IL!"
	}
	if bit(p, 22) {
		extra += " PAN"
	}
	return fmt.Sprintf("%s %s %s%s", mode, flags, daif, extra)
}

func vectorSlot(pc uint64) string {
	off := pc & 0x7ff
	if off&0x7f != 0 {
		return ""
	}
	src := []string{"current EL, SP0", "current EL, SPx", "lower EL, AArch64", "lower EL, AArch32"}[off>>9]
	kind := []string{"sync", "IRQ", "FIQ", "SError"}[(off>>7)&3]
	return fmt.Sprintf("vector +0x%03x: %s %s", off, kind, src)
}

// --- ELF symbols ------------------------------------------------------------

type sym struct {
	addr, size uint64
	name       string
}

var symtab []sym

func loadELF(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	ss, err := f.Symbols()
	if err != nil {
		return err
	}
	for _, s := range ss {
		t := elf.ST_TYPE(s.Info)
		if (t == elf.STT_FUNC || t == elf.STT_NOTYPE || t == elf.STT_OBJECT) && s.Value != 0 && s.Name != "" &&
			!strings.HasPrefix(s.Name, "$") && !strings.HasPrefix(s.Name, ".L") {
			symtab = append(symtab, sym{s.Value, s.Size, demangle(s.Name)})
		}
	}
	sort.Slice(symtab, func(i, j int) bool { return symtab[i].addr < symtab[j].addr })
	return nil
}

// demangle does a light cleanup of Rust legacy/v0 names: _ZN4core3fmt5write17h..E -> core::fmt::write
func demangle(s string) string {
	if !strings.HasPrefix(s, "_ZN") || !strings.HasSuffix(s, "E") {
		return s
	}
	body := s[3 : len(s)-1]
	var parts []string
	for len(body) > 0 {
		i := 0
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(body[:i])
		if err != nil || i+n > len(body) {
			return s
		}
		p := body[i : i+n]
		body = body[i+n:]
		if len(p) == 17 && p[0] == 'h' {
			continue // hash
		}
		p = strings.NewReplacer("$LT$", "<", "$GT$", ">", "$u20$", " ", "$C$", ",", "$RF$", "&", "..", "::", "$u7b$", "{", "$u7d$", "}").Replace(p)
		parts = append(parts, p)
	}
	return strings.Join(parts, "::")
}

func symbolize(a uint64) string {
	if len(symtab) == 0 {
		return ""
	}
	i := sort.Search(len(symtab), func(i int) bool { return symtab[i].addr > a }) - 1
	if i < 0 {
		return ""
	}
	s := symtab[i]
	if s.size != 0 && a >= s.addr+s.size && a-s.addr > 0x10000 {
		return ""
	}
	if a == s.addr {
		return " <" + s.name + ">"
	}
	return fmt.Sprintf(" <%s+0x%x>", s.name, a-s.addr)
}

// --- log parsing ------------------------------------------------------------

type event struct {
	line       int
	num        int
	name       string
	cpu        int
	from, to   int
	esr        uint64
	haveESR    bool
	far        uint64
	haveFar    bool
	elr        uint64
	haveElr    bool
	spsr       uint64
	haveSpsr   bool
	pc, pstate uint64
	havePC     bool
	extra      []string
	count      int
}

func (e *event) key() string {
	return fmt.Sprintf("%d/%d/%d/%x/%x/%x/%x", e.num, e.from, e.to, e.esr, e.elr, e.far, e.pc)
}

var (
	reTake   = regexp.MustCompile(`Taking exception (\d+) \[([^\]]*)\](?: on CPU (\d+))?`)
	reFromTo = regexp.MustCompile(`\.\.\.from EL(\d) to EL(\d)`)
	reESR    = regexp.MustCompile(`\.\.\.with ESR 0x([0-9a-fA-F]+)/0x([0-9a-fA-F]+)`)
	reFAR    = regexp.MustCompile(`\.\.\.with FAR 0x([0-9a-fA-F]+)`)
	reELR    = regexp.MustCompile(`\.\.\.with ELR 0x([0-9a-fA-F]+)`)
	reSPSR   = regexp.MustCompile(`\.\.\.with SPSR 0x([0-9a-fA-F]+)`)
	reTo     = regexp.MustCompile(`\.\.\.to EL(\d) PC 0x([0-9a-fA-F]+) PSTATE 0x([0-9a-fA-F]+)`)
	reEret   = regexp.MustCompile(`Exception return from AArch64 EL(\d) to AArch(\d\d) EL(\d) PC 0x([0-9a-fA-F]+)`)
	reInval  = regexp.MustCompile(`Invalid (read|write) at addr 0x([0-9a-fA-F]+), size (\d+), region '([^']*)'(?:, reason: (.*))?`)
	reMisc   = regexp.MustCompile(`^\.\.\.(handled as PSCI call|handling as semihosting call.*)`)
)

func hex(s string) uint64 { v, _ := strconv.ParseUint(s, 16, 64); return v }
func dec(s string) int    { v, _ := strconv.Atoi(s); return v }

type stats struct {
	byName  map[string]int
	byEC    map[uint64]int
	byPath  map[string]int
	byElr   map[uint64]int
	erets   map[string]int
	invalid []string
	lines   int
	events  int
}

func main() {
	esrFlag := flag.String("esr", "", "explain a single ESR value (hex) and exit")
	farFlag := flag.String("far", "", "FAR for -esr (hex), optional")
	toFlag := flag.Int("to", 2, "with -esr: EL the exception was taken to (enables stage-2 hints when 2)")
	elfFlag := flag.String("elf", "", "ELF with symbols to name PC/ELR addresses")
	irq := flag.Bool("irq", false, "show IRQ/FIQ/vIRQ events in the timeline (hidden by default, still counted)")
	eret := flag.Bool("eret", false, "show exception returns (ERET) in the timeline")
	last := flag.Int("n", 0, "show only the last N events of the timeline")
	quiet := flag.Bool("s", false, "summary only")
	noMap := flag.Bool("nomap", false, "don't name addresses using the QEMU virt memory map")
	noColor := flag.Bool("nocolor", false, "disable colors")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: qlog [flags] [qemu.log]   (stdin if no file)\n       qlog -esr 0x93c08007 [-far 0x9000018] [-to 1]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if st, err := os.Stdout.Stat(); *noColor || os.Getenv("NO_COLOR") != "" || err != nil || st.Mode()&os.ModeCharDevice == 0 {
		useColor = false
	}
	useVirtMap = !*noMap
	if *elfFlag != "" {
		if err := loadELF(*elfFlag); err != nil {
			fmt.Fprintln(os.Stderr, "qlog: elf:", err)
			os.Exit(1)
		}
	}

	if *esrFlag != "" {
		esr := hex(strings.TrimPrefix(strings.ToLower(*esrFlag), "0x"))
		far, haveFar := uint64(0), false
		if *farFlag != "" {
			far, haveFar = hex(strings.TrimPrefix(strings.ToLower(*farFlag), "0x")), true
		}
		printESR(esr, far, haveFar, -1, *toFlag, "")
		return
	}

	var in io.Reader = os.Stdin
	if flag.NArg() > 0 {
		f, err := os.Open(flag.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, "qlog:", err)
			os.Exit(1)
		}
		defer f.Close()
		in = f
	}

	st := stats{byName: map[string]int{}, byEC: map[uint64]int{}, byPath: map[string]int{},
		byElr: map[uint64]int{}, erets: map[string]int{}}
	var timeline []*event
	var cur *event

	flush := func() {
		if cur == nil {
			return
		}
		st.events++
		st.byName[cur.name]++
		st.byPath[fmt.Sprintf("EL%d -> EL%d", cur.from, cur.to)]++
		if cur.haveESR {
			st.byEC[bits(cur.esr, 31, 26)]++
		}
		if cur.haveElr && !isIRQ(cur.name) {
			st.byElr[cur.elr]++
		}
		if (!isIRQ(cur.name) || *irq) && !*quiet {
			if n := len(timeline); n > 0 && timeline[n-1].key() == cur.key() {
				timeline[n-1].count++
			} else {
				cur.count = 1
				timeline = append(timeline, cur)
			}
		}
		cur = nil
	}

	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	ln := 0
	for sc.Scan() {
		ln++
		l := strings.TrimSpace(sc.Text())
		if m := reTake.FindStringSubmatch(l); m != nil {
			flush()
			cpu := 0
			if m[3] != "" {
				cpu = dec(m[3])
			}
			cur = &event{line: ln, num: dec(m[1]), name: m[2], cpu: cpu, from: -1, to: -1}
			continue
		}
		if m := reEret.FindStringSubmatch(l); m != nil {
			flush()
			k := fmt.Sprintf("EL%s -> EL%s", m[1], m[3])
			st.erets[k]++
			if *eret && !*quiet {
				timeline = append(timeline, &event{line: ln, num: -1, name: "ERET", from: dec(m[1]), to: dec(m[3]),
					pc: hex(m[4]), havePC: true, count: 1})
			}
			continue
		}
		if m := reInval.FindStringSubmatch(l); m != nil {
			a := hex(m[2])
			st.invalid = append(st.invalid, fmt.Sprintf("line %d: invalid %s of %s bytes at 0x%x%s (region %q) %s",
				ln, m[1], m[3], a, mmioName(a), m[4], m[5]))
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case reFromTo.MatchString(l):
			m := reFromTo.FindStringSubmatch(l)
			cur.from, cur.to = dec(m[1]), dec(m[2])
		case reESR.MatchString(l):
			cur.esr, cur.haveESR = hex(reESR.FindStringSubmatch(l)[2]), true
		case reFAR.MatchString(l):
			cur.far, cur.haveFar = hex(reFAR.FindStringSubmatch(l)[1]), true
		case reELR.MatchString(l):
			cur.elr, cur.haveElr = hex(reELR.FindStringSubmatch(l)[1]), true
		case reSPSR.MatchString(l):
			cur.spsr, cur.haveSpsr = hex(reSPSR.FindStringSubmatch(l)[1]), true
		case reTo.MatchString(l):
			m := reTo.FindStringSubmatch(l)
			cur.to, cur.pc, cur.pstate, cur.havePC = dec(m[1]), hex(m[2]), hex(m[3]), true
			flush()
		case reMisc.MatchString(l):
			cur.extra = append(cur.extra, reMisc.FindStringSubmatch(l)[1])
		}
	}
	flush()
	st.lines = ln

	if *last > 0 && len(timeline) > *last {
		fmt.Println(dim(fmt.Sprintf("... %d earlier events hidden (-n %d)", len(timeline)-*last, *last)))
		timeline = timeline[len(timeline)-*last:]
	}
	for _, e := range timeline {
		printEvent(e)
	}
	printSummary(&st)
}

func isIRQ(name string) bool {
	switch name {
	case "IRQ", "FIQ", "Virtual IRQ", "Virtual FIQ", "Virtual SError":
		return true
	}
	return false
}

func printEvent(e *event) {
	if e.name == "ERET" {
		fmt.Printf("%s %s  EL%d -> EL%d  PC 0x%x%s\n", dim(fmt.Sprintf("%6d", e.line)), gray("eret"), e.from, e.to, e.pc, gray(symbolize(e.pc)))
		return
	}
	title := e.name
	col := fg
	if e.haveESR {
		switch bits(e.esr, 31, 26) {
		case 0x00, 0x21, 0x22, 0x25, 0x26, 0x2f, 0x0e:
			col = red
		case 0x20, 0x24:
			col = yellow
		case 0x15, 0x16, 0x17, 0x18, 0x01:
			col = blue
		case 0x3c:
			col = red
		}
	}
	rep := ""
	if e.count > 1 {
		rep = red(fmt.Sprintf("  x%d (loop!)", e.count))
	}
	path := ""
	if e.from >= 0 {
		path = fmt.Sprintf("EL%d -> EL%d", e.from, e.to)
	}
	fmt.Printf("%s %s  %s  %s%s\n", dim(fmt.Sprintf("%6d", e.line)), bold(col(title)), fg(path), dim(fmt.Sprintf("cpu%d", e.cpu)), rep)
	if e.haveESR {
		printESR(e.esr, e.far, e.haveFar, e.from, e.to, "       ")
	} else if e.haveFar {
		fmt.Printf("       %s 0x%x%s\n", gray("FAR "), e.far, gray(mmioName(e.far)))
	}
	if e.haveElr {
		saved := ""
		if e.haveSpsr {
			saved = "  " + dim("SPSR "+pstate(e.spsr))
		}
		fmt.Printf("       %s 0x%x%s%s\n", gray("ELR "), e.elr, green(symbolize(e.elr)), saved)
	}
	if e.havePC {
		vs := vectorSlot(e.pc)
		if vs != "" {
			vs = "  " + dim(vs)
		}
		fmt.Printf("       %s 0x%x%s  %s%s\n", gray("to  "), e.pc, green(symbolize(e.pc)), dim(pstate(e.pstate)), vs)
	}
	if e.count > 1 && e.haveElr {
		fmt.Printf("       %s same exception at the same ELR %d times: the handler returns without fixing the cause or advancing ELR\n", red(">"), e.count)
	}
	for _, x := range e.extra {
		fmt.Printf("       %s\n", yellow(x))
	}
	fmt.Println()
}

func printESR(esr, far uint64, haveFar bool, from, to int, pad string) {
	x := explainESR(esr, far, haveFar, from, to)
	short := ecTable[x.ec].short
	if short == "" {
		short = "EC?"
	}
	fmt.Printf("%s%s 0x%08x  %s %s  %s\n", pad, gray("ESR "), esr, dim(fmt.Sprintf("EC=0x%02x", x.ec)), fg(short), fg(x.summary))
	for _, d := range x.details {
		fmt.Printf("%s     %s\n", pad, gray(d))
	}
	for _, h := range x.hints {
		fmt.Printf("%s     %s %s\n", pad, yellow(">"), h)
	}
}

func printSummary(st *stats) {
	fmt.Println(bold(fg("summary")) + dim(fmt.Sprintf("  %d lines, %d exceptions", st.lines, st.events)))
	if st.events == 0 && len(st.erets) == 0 && len(st.invalid) == 0 {
		fmt.Println(gray("  no exceptions found. was QEMU run with -d int (and -D file)?"))
		return
	}
	table := func(title string, m map[string]int) {
		if len(m) == 0 {
			return
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
		fmt.Println("  " + gray(title))
		for _, k := range keys {
			fmt.Printf("    %8d  %s\n", m[k], k)
		}
	}
	table("by type", st.byName)
	ecs := map[string]int{}
	for ec, n := range st.byEC {
		ecs[fmt.Sprintf("0x%02x %-11s %s", ec, ecTable[ec].short, ecTable[ec].desc)] = n
	}
	table("by exception class", ecs)
	table("by EL transition", st.byPath)
	table("exception returns", st.erets)
	if len(st.byElr) > 0 {
		type kv struct {
			a uint64
			n int
		}
		var v []kv
		for a, n := range st.byElr {
			v = append(v, kv{a, n})
		}
		sort.Slice(v, func(i, j int) bool { return v[i].n > v[j].n })
		if len(v) > 8 {
			v = v[:8]
		}
		fmt.Println("  " + gray("hottest ELR (excluding interrupts)"))
		for _, x := range v {
			fmt.Printf("    %8d  0x%x%s\n", x.n, x.a, green(symbolize(x.a)))
		}
	}
	if len(st.invalid) > 0 {
		fmt.Println("  " + red("guest_errors: invalid accesses"))
		for i, s := range st.invalid {
			if i == 20 {
				fmt.Printf("    ... %d more\n", len(st.invalid)-20)
				break
			}
			fmt.Println("    " + s)
		}
	}
}
