package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/grandcat/zeroconf"

	"github.com/primodevstudio/lantern/internal/metadata"
	"github.com/primodevstudio/lantern/internal/scanner"
	"github.com/primodevstudio/lantern/internal/server"
	"github.com/primodevstudio/lantern/internal/store"
	"github.com/primodevstudio/lantern/internal/subtitles"
	"github.com/primodevstudio/lantern/internal/transcode"
	"github.com/primodevstudio/lantern/web"
)

var version = "dev"

const usage = `Lantern serves your own films and series to the web app and the Lantern mobile app.

Usage:
  lantern serve            start the server
  lantern demo [folder]    write a small sample library to try Lantern with
  lantern version

Settings come from the environment:
  LANTERN_LIBRARY          folders to scan, separated by commas (required)
  LANTERN_ADDR             listen address (default :8420)
  LANTERN_DATA             folder for the database and caches (default ./data)
  LANTERN_NAME             server name shown in the apps (default: the computer's name)
  LANTERN_ENCODER          auto, software, or an ffmpeg encoder such as h264_nvenc (default auto)
  LANTERN_MAX_TRANSCODES   how many videos may be converted at once (default 2)
  LANTERN_SCAN_MINUTES     how often to look for new files (default 15)
  LANTERN_DISCOVERY        set to 0 to stop announcing the server on the local network
  LANTERN_TMDB_TOKEN       TMDB API read access token, for posters, descriptions and
                           episode names (optional; your own poster.jpg files always win)
  LANTERN_LANGUAGE         language for those descriptions (default en-US)
  LANTERN_DEMO             set to 1 for a public demo: generates a sample library if
                           LANTERN_LIBRARY is unset, resets profiles and watch history on
                           start and at 03:00 UTC, and blocks PINs and profile removal
  PORT                     used as the port when LANTERN_ADDR is not set
  FFMPEG_PATH, FFPROBE_PATH  use specific ffmpeg binaries
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "demo":
		dir := "sample-library"
		if len(os.Args) > 2 {
			dir = os.Args[2]
		}
		if err = demo(dir); err == nil {
			fmt.Printf("\nSample library written to %s. Start Lantern with:\n  LANTERN_LIBRARY=%s lantern serve\n", dir, dir)
		}
	case "version", "--version", "-v":
		fmt.Println("lantern", version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func tool(name string) string {
	if p := os.Getenv(strings.ToUpper(name) + "_PATH"); p != "" {
		return p
	}
	p, _ := exec.LookPath(name)
	return p
}

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	demoMode := os.Getenv("LANTERN_DEMO") == "1" || os.Getenv("LANTERN_DEMO") == "true"
	dataDir := env("LANTERN_DATA", "data")

	var generateInto string
	if demoMode {
		var err error
		if generateInto, err = prepareDemo(dataDir); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}

	var roots []string
	for _, r := range strings.Split(os.Getenv("LANTERN_LIBRARY"), ",") {
		if r = strings.TrimSpace(r); r != "" {
			if st, err := os.Stat(r); err != nil || !st.IsDir() {
				return fmt.Errorf("library folder %q does not exist", r)
			}
			roots = append(roots, r)
		}
	}
	if len(roots) == 0 {
		return errors.New("set LANTERN_LIBRARY to one or more folders, e.g. LANTERN_LIBRARY=/media/films,/media/series")
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dataDir, "lantern.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if demoMode {
		if err := seedProfiles(st); err != nil {
			return fmt.Errorf("demo profiles: %w", err)
		}
	}

	ffmpeg, ffprobe := tool("ffmpeg"), tool("ffprobe")
	if ffprobe == "" {
		log.Warn("ffprobe not found; files will be listed but not inspected, and only direct play will work")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	enc := transcode.DetectEncoder(ctx, ffmpeg, env("LANTERN_ENCODER", "auto"))
	log.Info("video encoder", "encoder", enc.Label)

	cache := filepath.Join(dataDir, "cache")
	artDir := filepath.Join(cache, "art")
	sessions := transcode.NewManager(ffmpeg, ffprobe, cache, enc, log)
	sessions.CanToneMap = ffmpeg != "" && transcode.HasFilter(ffmpeg, "zscale")
	if n, err := strconv.Atoi(os.Getenv("LANTERN_MAX_TRANSCODES")); err == nil && n > 0 {
		sessions.MaxTranscodes = n
	} else if demoMode {
		sessions.MaxTranscodes = 1
	}

	sc := &scanner.Scanner{Store: st, Roots: roots, FFmpeg: ffmpeg, FFprobe: ffprobe, ArtDir: artDir, Log: log}
	if token := env("LANTERN_TMDB_TOKEN", os.Getenv("TMDB_READ_ACCESS_TOKEN")); token != "" && !demoMode {
		absArt, _ := filepath.Abs(artDir)
		meta := &metadata.Enricher{Store: st, Token: token, ArtDir: absArt, Language: env("LANTERN_LANGUAGE", "en-US"), Log: log}
		sc.AfterScan = func(ctx context.Context) {
			if err := meta.Run(ctx); err != nil && ctx.Err() == nil {
				log.Error("artwork and descriptions from TMDB", "err", err)
			}
		}
		log.Info("TMDB lookups on", "language", meta.Language)
	}

	name := os.Getenv("LANTERN_NAME")
	if name == "" && demoMode {
		name = "Lantern demo"
	}
	if name == "" {
		name, _ = os.Hostname()
	}
	srv := &server.Server{
		Name: name, Version: version, Store: st, Scanner: sc, Sessions: sessions,
		Subtitles: &subtitles.Converter{FFmpeg: ffmpeg, CacheDir: filepath.Join(cache, "subtitles")},
		ArtDir:    artDir, Log: log, Started: time.Now(), Demo: demoMode, TMDB: sc.AfterScan != nil,
	}
	if dist, err := fs.Sub(web.Dist, "dist"); err == nil {
		srv.Web = dist
	}

	minutes, err := strconv.Atoi(env("LANTERN_SCAN_MINUTES", "15"))
	if err != nil || minutes < 1 {
		minutes = 15
	}
	go sc.Watch(ctx, time.Duration(minutes)*time.Minute)
	if generateInto != "" {
		go func() {
			log.Info("demo: generating the sample library in the background")
			if err := generateSample(generateInto); err != nil {
				log.Error("demo: could not generate the sample library", "err", err)
				return
			}
			if err := sc.Scan(ctx); err != nil {
				log.Error("demo: scan failed", "err", err)
			}
			log.Info("demo: sample library ready")
		}()
	}
	go sessions.Reap(ctx, 2*time.Minute)

	if demoMode {
		// Exit at the nightly reset time; the host restarts the process,
		// which resets profiles and watch history.
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, nextReset(time.Now().UTC()))
		defer cancel()
	}

	addr := env("LANTERN_ADDR", ":"+env("PORT", "8420"))
	httpSrv := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	if os.Getenv("LANTERN_DISCOVERY") != "0" && !demoMode {
		if mdns, err := announce(name, addr); err != nil {
			log.Warn("could not announce on the local network", "err", err)
		} else {
			defer mdns.Shutdown()
		}
	}

	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpSrv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", addr, "library", strings.Join(roots, ", "), "version", version)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// announce advertises the server over mDNS so the mobile app can find it
// without typing an address.
func announce(name, addr string) (*zeroconf.Server, error) {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	return zeroconf.Register(name, "_lantern._tcp", "local.", port, []string{"version=" + version}, nil)
}
