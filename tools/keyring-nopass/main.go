// keyring-nopass -- removes the password of the gnome-keyring "login" keyring so
// it never shows the "unlock keyring" prompt again (the GDM login password is
// NOT touched: you still type it to log in).
//
// A keyring without password is stored unencrypted in ~/.local/share/keyrings
// (the disk itself is LUKS-encrypted). A backup of the current keyring file is
// written next to it first; to undo, put the backup back and log out/in.
//
// Asks for the current keyring password (normally your login password) without
// echo. Talks to the daemon over D-Bus, the same call seahorse uses.
//
// Build: go build -o ~/.local/bin/keyring-nopass .
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/term"
)

const (
	dest       = "org.freedesktop.secrets"
	servicePth = dbus.ObjectPath("/org/freedesktop/secrets")
	loginPth   = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
	guilty     = "org.gnome.keyring.InternalUnsupportedGuiltRiddenInterface"
)

// secret is the Secret Service (oayays) struct.
type secret struct {
	Session     dbus.ObjectPath
	Params      []byte
	Value       []byte
	ContentType string
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "keyring-nopass: "+f+"\n", a...)
	os.Exit(1)
}

func readPassword() []byte {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "contraseña actual del llavero (la de tu usuario): ")
		p, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			die("%v", err)
		}
		return p
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n') // non-interactive use
	if err != nil && err != io.EOF {
		die("%v", err)
	}
	return []byte(strings.TrimRight(line, "\r\n"))
}

func backup() string {
	home, _ := os.UserHomeDir()
	src := filepath.Join(home, ".local/share/keyrings/login.keyring")
	b, err := os.ReadFile(src)
	if err != nil {
		die("no encuentro el llavero %s: %v", src, err)
	}
	dst := src + ".bak-" + time.Now().Format("20060102-150405")
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		die("no pude hacer la copia: %v", err)
	}
	return dst
}

func main() {
	bus, err := dbus.SessionBus()
	if err != nil {
		die("sin bus de sesión: %v", err)
	}
	svc := bus.Object(dest, servicePth)
	login := bus.Object(dest, loginPth)

	if _, err := login.GetProperty("org.freedesktop.Secret.Collection.Locked"); err != nil {
		die("no existe el llavero 'login': %v", err)
	}

	var out dbus.Variant
	var session dbus.ObjectPath
	if err := svc.Call("org.freedesktop.Secret.Service.OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&out, &session); err != nil {
		die("OpenSession: %v", err)
	}
	defer bus.Object(dest, session).Call("org.freedesktop.Secret.Session.Close", 0)

	old := readPassword()
	bak := backup()

	cur := secret{session, []byte{}, old, "text/plain"}
	empty := secret{session, []byte{}, []byte{}, "text/plain"}
	if err := svc.Call(guilty+".ChangeWithMasterPassword", 0, loginPth, cur, empty).Err; err != nil {
		os.Remove(bak) // nothing changed
		die("no se pudo cambiar (¿contraseña incorrecta?): %v", err)
	}
	// make sure it is open right now too
	svc.Call(guilty+".UnlockWithMasterPassword", 0, loginPth, empty)

	locked, _ := login.GetProperty("org.freedesktop.Secret.Collection.Locked")
	fmt.Printf("listo: el llavero ya no tiene contraseña (bloqueado ahora: %v)\n", locked.Value())
	fmt.Printf("copia del llavero anterior: %s\n", bak)
}
