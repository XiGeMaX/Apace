//go:build fnos

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/xigemax/apace/internal/fnos"
	"github.com/xigemax/apace/internal/runuser"
	"github.com/xigemax/apace/internal/version"
)

func main() {
	if version.Requested(os.Args) {
		fmt.Println(version.Display("apace-fnos"))
		return
	}
	runuser.HardenUmask()
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: apace-fnos serve|lifecycle start|stop|status|version")
		os.Exit(2)
	}
	paths, err := fnos.LoadPaths()
	if err != nil && os.Args[1] != "version" {
		reportError(err)
		os.Exit(1)
	}
	requiresUnprivilegedUser := os.Args[1] == "serve" ||
		(os.Args[1] == "lifecycle" && len(os.Args) == 3 && os.Args[2] == "start")
	if requiresUnprivilegedUser {
		if err := runuser.EnsureUnprivileged("apace-fnos"); err != nil {
			reportError(err)
			os.Exit(1)
		}
	}

	switch os.Args[1] {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := fnos.Run(ctx, paths); err != nil {
			reportError(err)
			os.Exit(1)
		}
	case "lifecycle":
		if len(os.Args) != 3 {
			reportError(fmt.Errorf("usage: lifecycle start|stop|status"))
			os.Exit(2)
		}
		switch os.Args[2] {
		case "start":
			if err := fnos.Start(paths); err != nil {
				reportError(err)
				os.Exit(1)
			}
		case "stop":
			if err := fnos.Stop(paths); err != nil {
				reportError(err)
				os.Exit(1)
			}
		case "status":
			os.Exit(fnos.Status(paths))
		default:
			reportError(fmt.Errorf("unsupported lifecycle action: %s", os.Args[2]))
			os.Exit(2)
		}
	case "version":
		fmt.Println(strings.TrimSpace(version.String()))
	default:
		fmt.Fprintf(os.Stderr, "unsupported command: %s\n", os.Args[1])
		os.Exit(2)
	}
}

func reportError(err error) {
	message := strings.TrimSpace(err.Error())
	fmt.Fprintln(os.Stderr, message)
	if path := strings.TrimSpace(os.Getenv("TRIM_TEMP_LOGFILE")); path != "" {
		file, openErr := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if openErr == nil {
			_, _ = fmt.Fprintln(file, message)
			_ = file.Close()
		}
	}
}
