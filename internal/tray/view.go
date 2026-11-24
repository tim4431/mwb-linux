// Package tray implements mwb-tray, a status icon that shows whether the mwb
// client is connected and starts, stops and configures its systemd user unit.
//
// The tray never talks to the Windows peer itself. It combines two local
// sources: the unit's state from systemd, and the connection state the client
// publishes through package status.
package tray

import (
	"fmt"

	"github.com/lucky-verma/mwb-linux/internal/status"
)

// Icon selects the tray glyph.
type Icon int

const (
	// IconStopped: the client is not running.
	IconStopped Icon = iota
	// IconWaiting: the client is running but not connected, or changing state.
	IconWaiting
	// IconConnected: the client completed a handshake with the peer.
	IconConnected
	// IconError: the client exited with an error or cannot be managed.
	IconError
)

// Unit is the part of the client's systemd user unit state the tray shows.
type Unit struct {
	// Found reports whether systemd knows a unit file for the client.
	Found bool
	// Active is the unit's ActiveState: active, reloading, activating,
	// deactivating, inactive or failed.
	Active string
	// Sub is the unit's SubState; "auto-restart" means systemd is waiting to
	// restart the client after it exited with an error.
	Sub string
	// Enabled reports whether the unit starts at login.
	Enabled bool
	// MainPID is the client's process ID while the unit runs.
	MainPID uint32
}

// Action is what the start/stop menu entry does when clicked.
type Action int

const (
	// ActionStart starts the unit.
	ActionStart Action = iota
	// ActionStop stops the unit.
	ActionStop
)

// Label is the menu text for the action.
func (a Action) Label() string {
	if a == ActionStop {
		return "Stop"
	}
	return "Start"
}

// View is everything the tray shows for one snapshot of state.
type View struct {
	Icon Icon
	// Status is the first, non-clickable menu line.
	Status  string
	Tooltip string

	Toggle        Action
	ToggleEnabled bool
	CanRestart    bool

	StartAtLogin   bool
	CanChangeLogin bool
	ManagedOutside bool // a client runs that the unit does not own
}

// Describe derives the view from the unit state and the client's published
// status. st must be nil unless its writer process is still alive; a status
// file left behind by a killed client carries no information.
func Describe(u Unit, st *status.Status) View {
	v := View{
		Toggle:         ActionStart,
		StartAtLogin:   u.Enabled,
		CanChangeLogin: u.Found,
	}

	switch {
	case !u.Found:
		v.Icon, v.Status = IconError, "mwb service not installed"

	case u.Active == "active" || u.Active == "reloading":
		v.Toggle, v.ToggleEnabled, v.CanRestart = ActionStop, true, true
		if st != nil && st.PID > 0 && uint32(st.PID) == u.MainPID {
			v.Icon, v.Status = connectionView(st)
		} else {
			// The running build predates status publishing.
			v.Icon, v.Status = IconWaiting, "Running (connection status unavailable)"
		}

	case u.Active == "activating" && u.Sub == "auto-restart":
		v.Toggle, v.ToggleEnabled = ActionStop, true
		v.Icon, v.Status = IconError, "Restarting after an error…"

	case u.Active == "activating":
		v.Toggle, v.ToggleEnabled = ActionStop, true
		v.Icon, v.Status = IconWaiting, "Starting…"

	case u.Active == "deactivating":
		v.Toggle = ActionStop
		v.Icon, v.Status = IconWaiting, "Stopping…"

	case st != nil:
		// A client started by hand, outside the unit. Starting the unit would
		// fail to bind the port, and stopping it is not ours to do.
		v.Toggle, v.ManagedOutside = ActionStop, true
		v.Icon, v.Status = connectionView(st)
		v.Status += " (started outside the service)"

	case u.Active == "failed":
		v.ToggleEnabled = true
		v.Icon, v.Status = IconError, "Stopped after an error"

	default:
		v.ToggleEnabled = true
		v.Icon, v.Status = IconStopped, "Stopped"
	}

	v.Tooltip = "Mouse Without Borders: " + v.Status
	if st != nil && !st.Since.IsZero() && (v.Icon == IconConnected || v.Icon == IconWaiting) {
		v.Tooltip += " since " + st.Since.Local().Format("15:04")
	}
	return v
}

func connectionView(st *status.Status) (Icon, string) {
	switch st.State {
	case status.StateConnected:
		name := st.Remote
		if name == "" {
			name = st.Host
		}
		return IconConnected, fmt.Sprintf("Connected to %s", name)
	default:
		return IconWaiting, fmt.Sprintf("Connecting to %s…", st.Host)
	}
}
