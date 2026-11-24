package tray

import (
	"strings"
	"testing"
	"time"

	"github.com/lucky-verma/mwb-linux/internal/status"
)

func connected(pid int) *status.Status {
	return &status.Status{
		State:  status.StateConnected,
		Host:   "192.0.2.10",
		Remote: "WINBOX",
		Since:  time.Date(2026, 11, 23, 17, 44, 0, 0, time.Local),
		PID:    pid,
	}
}

func connecting(pid int) *status.Status {
	return &status.Status{State: status.StateConnecting, Host: "192.0.2.10", PID: pid}
}

func TestDescribe(t *testing.T) {
	running := Unit{Found: true, Active: "active", Sub: "running", Enabled: true, MainPID: 42}
	stopped := Unit{Found: true, Active: "inactive", Sub: "dead", Enabled: true}

	tests := []struct {
		name string
		unit Unit
		st   *status.Status

		icon          Icon
		statusText    string
		toggle        Action
		toggleEnabled bool
		canRestart    bool
		outside       bool
	}{
		{
			name: "connected", unit: running, st: connected(42),
			icon: IconConnected, statusText: "Connected to WINBOX",
			toggle: ActionStop, toggleEnabled: true, canRestart: true,
		},
		{
			name: "connecting", unit: running, st: connecting(42),
			icon: IconWaiting, statusText: "Connecting to 192.0.2.10…",
			toggle: ActionStop, toggleEnabled: true, canRestart: true,
		},
		{
			name: "connected peer without a name falls back to host",
			unit: running, st: &status.Status{State: status.StateConnected, Host: "192.0.2.10", PID: 42},
			icon: IconConnected, statusText: "Connected to 192.0.2.10",
			toggle: ActionStop, toggleEnabled: true, canRestart: true,
		},
		{
			name: "running build without status publishing", unit: running, st: nil,
			icon: IconWaiting, statusText: "Running (connection status unavailable)",
			toggle: ActionStop, toggleEnabled: true, canRestart: true,
		},
		{
			name: "status from a different process is ignored", unit: running, st: connected(7),
			icon: IconWaiting, statusText: "Running (connection status unavailable)",
			toggle: ActionStop, toggleEnabled: true, canRestart: true,
		},
		{
			name: "stopped", unit: stopped,
			icon: IconStopped, statusText: "Stopped",
			toggle: ActionStart, toggleEnabled: true,
		},
		{
			name: "failed", unit: Unit{Found: true, Active: "failed", Sub: "failed"},
			icon: IconError, statusText: "Stopped after an error",
			toggle: ActionStart, toggleEnabled: true,
		},
		{
			name: "waiting to restart after a crash", unit: Unit{Found: true, Active: "activating", Sub: "auto-restart"},
			icon: IconError, statusText: "Restarting after an error…",
			toggle: ActionStop, toggleEnabled: true,
		},
		{
			name: "starting", unit: Unit{Found: true, Active: "activating", Sub: "start"},
			icon: IconWaiting, statusText: "Starting…",
			toggle: ActionStop, toggleEnabled: true,
		},
		{
			name: "stopping", unit: Unit{Found: true, Active: "deactivating", Sub: "stop-sigterm"},
			icon: IconWaiting, statusText: "Stopping…",
			toggle: ActionStop,
		},
		{
			name: "client started by hand while the unit is stopped", unit: stopped, st: connected(99),
			icon: IconConnected, statusText: "Connected to WINBOX (started outside the service)",
			toggle: ActionStop, outside: true,
		},
		{
			name: "unit not installed", unit: Unit{Active: "inactive"},
			icon: IconError, statusText: "mwb service not installed",
			toggle: ActionStart,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := Describe(tt.unit, tt.st)
			if v.Icon != tt.icon {
				t.Errorf("Icon = %v, want %v", v.Icon, tt.icon)
			}
			if v.Status != tt.statusText {
				t.Errorf("Status = %q, want %q", v.Status, tt.statusText)
			}
			if v.Toggle != tt.toggle || v.ToggleEnabled != tt.toggleEnabled {
				t.Errorf("toggle = %v enabled=%v, want %v enabled=%v", v.Toggle, v.ToggleEnabled, tt.toggle, tt.toggleEnabled)
			}
			if v.CanRestart != tt.canRestart {
				t.Errorf("CanRestart = %v, want %v", v.CanRestart, tt.canRestart)
			}
			if v.ManagedOutside != tt.outside {
				t.Errorf("ManagedOutside = %v, want %v", v.ManagedOutside, tt.outside)
			}
			if v.StartAtLogin != tt.unit.Enabled || v.CanChangeLogin != tt.unit.Found {
				t.Errorf("login = %v/%v, want %v/%v", v.StartAtLogin, v.CanChangeLogin, tt.unit.Enabled, tt.unit.Found)
			}
			if !strings.HasPrefix(v.Tooltip, "Mouse Without Borders: "+tt.statusText) {
				t.Errorf("Tooltip = %q does not lead with the status", v.Tooltip)
			}
		})
	}
}

func TestDescribeTooltipShowsConnectedSince(t *testing.T) {
	v := Describe(Unit{Found: true, Active: "active", MainPID: 42}, connected(42))
	if want := "Mouse Without Borders: Connected to WINBOX since 17:44"; v.Tooltip != want {
		t.Fatalf("Tooltip = %q, want %q", v.Tooltip, want)
	}
}

func TestActionLabel(t *testing.T) {
	if ActionStart.Label() != "Start" || ActionStop.Label() != "Stop" {
		t.Fatalf("labels = %q/%q", ActionStart.Label(), ActionStop.Label())
	}
}
