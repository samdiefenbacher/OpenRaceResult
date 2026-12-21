// OpenRaceResult reads RFID race-timing hardware over USB serial or TCP,
// stores passings, and relays them to web services. See README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/app"
	"github.com/samdiefenbacher/OpenRaceResult/internal/server"
)

var version = "dev" // set with -ldflags "-X main.version=..."

func main() {
	listen := flag.String("listen", "127.0.0.1:8360", "address for the web UI and API (use 0.0.0.0:8360 to allow other devices on the network)")
	dataDir := flag.String("data", defaultDataDir(), "folder for the database and raw device log")
	noBrowser := flag.Bool("no-browser", false, "don't open the web UI on start")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, *dataDir, log)
	if err != nil {
		log.Error("start failed", "err", err)
		os.Exit(1)
	}
	defer a.Close()

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Error("cannot listen; is OpenRaceResult already running?", "addr", *listen, "err", err)
		if !*noBrowser {
			openBrowser(uiURL(*listen)) // bring up the running copy instead
		}
		os.Exit(1)
	}
	srv := &http.Server{Handler: server.New(a, version, stop), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			stop()
		}
	}()

	url := uiURL(ln.Addr().String())
	log.Info("OpenRaceResult running", "version", version, "ui", url, "data", *dataDir)
	if !*noBrowser {
		openBrowser(url)
	}

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func uiURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func defaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "OpenRaceResult")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
