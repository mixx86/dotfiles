# ~/.gdbinit -- minimal
set confirm off
set pagination off
set verbose off
set print pretty on
set print array on
set print asm-demangle on
set disassembly-flavor intel
set history save on
set history size 10000
set history filename ~/.gdb_history
set debuginfod enabled on
set style enabled on

# qemu -s -S  ->  (gdb) qemu
define qemu
  target remote :1234
end
document qemu
Attach to qemu gdbstub on :1234 (qemu -s -S).
end
