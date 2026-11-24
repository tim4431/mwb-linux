package tray

import (
	"errors"
	"os/exec"
	"syscall"

	"github.com/godbus/dbus/v5"
)

// launch starts a desktop helper without waiting for it to exit, reaping it in
// the background so it does not linger as a zombie.
func launch(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// openFile opens path in the user's default application for its type.
func openFile(path string) error {
	return launch("xdg-open", path)
}

// openLog follows the unit's journal in a terminal window.
func openLog(unit string) error {
	follow := []string{"journalctl", "--user", "--unit", unit, "--follow", "--lines", "200"}
	if term, err := exec.LookPath("xdg-terminal-exec"); err == nil {
		return launch(term, follow...)
	}
	if term, err := exec.LookPath("x-terminal-emulator"); err == nil {
		return launch(term, append([]string{"-e"}, follow...)...)
	}
	return errors.New("no terminal found; install xdg-terminal-exec, or run: " +
		"journalctl --user -u " + unit + " -f")
}

// notify shows a desktop notification. It is best effort: the tray has no
// window, so a notification is the only way to report a failed action.
func notify(conn *dbus.Conn, summary, body string) error {
	obj := conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	return obj.Call("org.freedesktop.Notifications.Notify", 0,
		"Mouse Without Borders", // app_name
		uint32(0),               // replaces_id
		"input-mouse",           // app_icon
		summary,
		body,
		[]string{},                // actions
		map[string]dbus.Variant{}, // hints
		int32(-1),                 // expire_timeout: server default
	).Err
}

// processAlive reports whether a process with this ID exists. EPERM means it
// exists but belongs to another user, which still counts.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// trayBusName is claimed on the session bus so only one tray runs per login,
// for example when it is both autostarted and launched from the app grid.
const trayBusName = "io.github.lucky_verma.mwb_linux.Tray"

// ErrAlreadyRunning is returned by Run when another tray owns trayBusName.
var ErrAlreadyRunning = errors.New("mwb-tray is already running")

func claimSingleInstance(conn *dbus.Conn) error {
	reply, err := conn.RequestName(trayBusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return ErrAlreadyRunning
	}
	return nil
}
