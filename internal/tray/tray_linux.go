package tray

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"github.com/lucky-verma/mwb-linux/internal/status"
)

// pollInterval is how often the tray re-reads the unit and status file. Both
// are local and cheap; actions also trigger an immediate refresh.
const pollInterval = 2 * time.Second

// Options configures Run.
type Options struct {
	// Unit is the client's systemd user unit, normally "mwb.service".
	Unit string
	// ConfigPath is the client config opened by "Edit settings…".
	ConfigPath string
	// StatusPath is the client's status file; empty disables connection status.
	StatusPath string
}

// Run shows the tray icon and blocks until the user quits it or the process
// receives SIGINT or SIGTERM. It returns ErrAlreadyRunning if another tray is
// active in this session.
func Run(opts Options) error {
	// A private connection: systray closes the shared session bus on exit.
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := claimSingleInstance(conn); err != nil {
		return err
	}

	t := &tray{
		opts:    opts,
		conn:    conn,
		sd:      &systemd{conn: conn, unit: opts.Unit},
		refresh: make(chan struct{}, 1),
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		if _, ok := <-sigCh; ok {
			systray.Quit()
		}
	}()

	systray.Run(t.onReady, nil)
	return nil
}

type tray struct {
	opts Options
	conn *dbus.Conn
	sd   *systemd

	statusItem, toggle, restart, login, settings, logs, quit *systray.MenuItem

	view    View
	shown   bool // view has been applied at least once
	refresh chan struct{}
}

func (t *tray) onReady() {
	systray.SetTitle("Mouse Without Borders")

	t.statusItem = systray.AddMenuItem("Checking…", "")
	t.statusItem.Disable()
	systray.AddSeparator()
	t.toggle = systray.AddMenuItem(ActionStart.Label(), "Start or stop the mwb client")
	t.restart = systray.AddMenuItem("Restart", "Restart the client, for example after editing settings")
	systray.AddSeparator()
	t.login = systray.AddMenuItemCheckbox("Start at login", "Run the mwb client when you log in", false)
	t.settings = systray.AddMenuItem("Edit settings…", t.opts.ConfigPath)
	t.logs = systray.AddMenuItem("Show log…", "Follow the client's log in a terminal")
	systray.AddSeparator()
	t.quit = systray.AddMenuItem("Quit tray icon", "Close this icon; the mwb client keeps running")

	t.update()
	go t.loop()
}

// loop owns all tray state: every click, poll and refresh is handled here, so
// nothing needs locking.
func (t *tray) loop() {
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()

	for {
		select {
		case <-tick.C:
		case <-t.refresh:

		case <-t.toggle.ClickedCh:
			if t.view.Toggle == ActionStop {
				t.do("stop mwb", t.sd.Stop)
			} else {
				t.do("start mwb", t.sd.Start)
			}
		case <-t.restart.ClickedCh:
			t.do("restart mwb", t.sd.Restart)
		case <-t.login.ClickedCh:
			enable := !t.view.StartAtLogin
			t.do("change start at login", func() error { return t.sd.SetEnabled(enable) })
		case <-t.settings.ClickedCh:
			t.do("open settings", t.openSettings)
		case <-t.logs.ClickedCh:
			t.do("open the log", func() error { return openLog(t.opts.Unit) })

		case <-t.quit.ClickedCh:
			systray.Quit()
			return
		}
		t.update()
	}
}

// do runs a menu action, reports a failure as a notification, and schedules a
// second refresh to catch state changes that land just after the click.
func (t *tray) do(what string, action func() error) {
	if err := action(); err != nil {
		slog.Error("tray action failed", "action", what, "err", err)
		if nerr := notify(t.conn, "Could not "+what, err.Error()); nerr != nil {
			slog.Debug("notification failed", "err", nerr)
		}
	}
	time.AfterFunc(time.Second, t.requestRefresh)
}

func (t *tray) requestRefresh() {
	select {
	case t.refresh <- struct{}{}:
	default: // a refresh is already pending
	}
}

func (t *tray) openSettings() error {
	if _, err := os.Stat(t.opts.ConfigPath); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s does not exist; create it as described in the README", t.opts.ConfigPath)
	}
	return openFile(t.opts.ConfigPath)
}

// update reads current state and applies it to the icon and menu.
func (t *tray) update() {
	var v View
	if u, err := t.sd.State(); err != nil {
		slog.Warn("cannot read service state", "unit", t.opts.Unit, "err", err)
		v = View{
			Icon:    IconError,
			Status:  "Service state unavailable",
			Tooltip: "Mouse Without Borders: cannot reach systemd",
		}
	} else {
		v = Describe(u, t.readStatus())
	}

	if t.shown && v == t.view {
		return
	}
	if !t.shown || v.Icon != t.view.Icon {
		systray.SetIcon(iconPNG(v.Icon))
	}
	systray.SetTooltip(v.Tooltip)
	t.statusItem.SetTitle(v.Status)
	t.toggle.SetTitle(v.Toggle.Label())
	setEnabled(t.toggle, v.ToggleEnabled)
	setEnabled(t.restart, v.CanRestart)
	if v.StartAtLogin {
		t.login.Check()
	} else {
		t.login.Uncheck()
	}
	setEnabled(t.login, v.CanChangeLogin)

	t.view, t.shown = v, true
}

// readStatus returns the client's published status, or nil if there is none
// or the process that wrote it has exited.
func (t *tray) readStatus() *status.Status {
	if t.opts.StatusPath == "" {
		return nil
	}
	st, err := status.Read(t.opts.StatusPath)
	if err != nil || !processAlive(st.PID) {
		return nil
	}
	return &st
}

func setEnabled(item *systray.MenuItem, enabled bool) {
	if enabled {
		item.Enable()
	} else {
		item.Disable()
	}
}
