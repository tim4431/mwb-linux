package tray

import (
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	systemdName    = "org.freedesktop.systemd1"
	systemdPath    = dbus.ObjectPath("/org/freedesktop/systemd1")
	managerIface   = "org.freedesktop.systemd1.Manager"
	unitIface      = "org.freedesktop.systemd1.Unit"
	serviceIface   = "org.freedesktop.systemd1.Service"
	propertiesCall = "org.freedesktop.DBus.Properties.GetAll"
)

// systemd manages one unit through the user's systemd instance, which serves
// the same D-Bus API on the session bus that `systemctl --user` uses. A user
// manager acts on its own units without polkit prompts.
type systemd struct {
	conn *dbus.Conn
	unit string
}

func (s *systemd) manager() dbus.BusObject {
	return s.conn.Object(systemdName, systemdPath)
}

// State reads the unit's current state. LoadUnit, unlike GetUnit, also answers
// for a stopped unit that systemd has garbage-collected from memory.
func (s *systemd) State() (Unit, error) {
	var path dbus.ObjectPath
	if err := s.manager().Call(managerIface+".LoadUnit", 0, s.unit).Store(&path); err != nil {
		return Unit{}, fmt.Errorf("load %s: %w", s.unit, err)
	}
	obj := s.conn.Object(systemdName, path)

	var props map[string]dbus.Variant
	if err := obj.Call(propertiesCall, 0, unitIface).Store(&props); err != nil {
		return Unit{}, fmt.Errorf("read %s state: %w", s.unit, err)
	}
	str := func(name string) string {
		v, _ := props[name].Value().(string)
		return v
	}
	u := Unit{
		Found:   str("LoadState") != "not-found",
		Active:  str("ActiveState"),
		Sub:     str("SubState"),
		Enabled: str("UnitFileState") == "enabled",
	}
	if u.Found {
		if v, err := obj.GetProperty(serviceIface + ".MainPID"); err == nil {
			u.MainPID, _ = v.Value().(uint32)
		}
	}
	return u, nil
}

// Start, Stop and Restart queue a job for the unit and return once systemd
// accepted it; the poll loop observes the resulting state change.
func (s *systemd) Start() error   { return s.job("StartUnit") }
func (s *systemd) Stop() error    { return s.job("StopUnit") }
func (s *systemd) Restart() error { return s.job("RestartUnit") }

func (s *systemd) job(method string) error {
	return s.manager().Call(managerIface+"."+method, 0, s.unit, "replace").Err
}

// SetEnabled enables or disables starting the unit at login, the equivalent of
// `systemctl --user enable|disable`.
func (s *systemd) SetEnabled(enabled bool) error {
	var call *dbus.Call
	if enabled {
		// EnableUnitFiles(files, runtime, force)
		call = s.manager().Call(managerIface+".EnableUnitFiles", 0, []string{s.unit}, false, false)
	} else {
		// DisableUnitFiles(files, runtime)
		call = s.manager().Call(managerIface+".DisableUnitFiles", 0, []string{s.unit}, false)
	}
	if call.Err != nil {
		return call.Err
	}
	// systemctl reloads after changing install symlinks so the manager's view
	// of the unit file state matches the disk; do the same.
	return s.manager().Call(managerIface+".Reload", 0).Err
}
