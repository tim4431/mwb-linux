// cmd/mwb-tray/main.go
//
// mwb-tray shows the mwb client's connection state in the desktop's status
// area and starts, stops and configures its systemd user unit.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/lucky-verma/mwb-linux/internal/config"
	"github.com/lucky-verma/mwb-linux/internal/status"
	"github.com/lucky-verma/mwb-linux/internal/tray"
)

func main() {
	configPath := flag.String("config", config.DefaultPath(), "client config opened by \"Edit settings…\"")
	unit := flag.String("unit", "mwb.service", "systemd user unit that runs the client")
	debug := flag.Bool("debug", false, "enable debug logging")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	err := tray.Run(tray.Options{
		Unit:       *unit,
		ConfigPath: *configPath,
		StatusPath: status.DefaultPath(),
	})
	switch {
	case errors.Is(err, tray.ErrAlreadyRunning):
		fmt.Fprintln(os.Stderr, err)
	case err != nil:
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
