package main

import (
	"bytes"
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
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/ffmpeg"
	"github.com/marcatos/cuearr/internal/adapters/audio/flacsplit"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/pcm"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/adapters/auth"
	"github.com/marcatos/cuearr/internal/adapters/config"
	fsadapter "github.com/marcatos/cuearr/internal/adapters/fs"
	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/adapters/lidarr"
	"github.com/marcatos/cuearr/internal/adapters/logging"
	"github.com/marcatos/cuearr/internal/adapters/notify"
	"github.com/marcatos/cuearr/internal/adapters/splitter/native"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: cuearr <version|serve|healthcheck|backup|restore|check|support-bundle> [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "serve":
		os.Args = append(os.Args[:1], os.Args[2:]...)
		if err := runServe(); err != nil {
			fmt.Fprintf(os.Stderr, "serve: %v\n", err)
			os.Exit(1)
		}
	case "healthcheck":
		if err := runHealthcheck(os.Args[2:], nil); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
			os.Exit(1)
		}
	case "check":
		os.Exit(runCheck(os.Args[2:], os.Stdout, os.Stderr))
	case "support-bundle":
		os.Exit(runSupportBundle(os.Args[2:], os.Stdout, os.Stderr))
	case "backup":
		if err := runBackup(os.Args[2:], logging.New("info")); err != nil {
			fmt.Fprintf(os.Stderr, "backup: %v\n", err)
			os.Exit(1)
		}
	case "restore":
		if err := runRestore(os.Args[2:], logging.New("info")); err != nil {
			fmt.Fprintf(os.Stderr, "restore: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(2)
	}
}

func runServe() error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configPath := fs.String("config", "configs/cuearr.yaml", "path to YAML config file")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	log := logging.New(cfg.LogLevel)
	slog.SetDefault(log)
	log.Info("cuearr serve starting", "version", version, "config", *configPath)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return serve(ctx, cfg, log, app.ScanAll)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger, scanAll func(context.Context, []string, int, func(string) error) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if cfg.DataDir == "" {
		return fmt.Errorf("data_dir is required")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("data_dir: %w", err)
	}

	dbPath := filepath.Join(cfg.DataDir, "cuearr.db")
	store, err := sqlite.Open(dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	log.Info("sqlite opened", "path", dbPath)

	settingsStore := store.Settings()
	if _, changed, err := auth.Bootstrap(ctx, settingsStore); err != nil {
		return fmt.Errorf("auth bootstrap: %w", err)
	} else if changed {
		log.Info("auth settings bootstrapped from environment")
	}
	defaultSettings := domain.Settings{
		WatchDirs: append([]string(nil), cfg.WatchDirs...),
		OutDir:    cfg.OutDir,
		InPlace:   cfg.InPlace,
		Engine:    cfg.Engine,
	}
	runtimeSettings, seeded, err := app.LoadRuntimeSettings(ctx, settingsStore, defaultSettings)
	if err != nil {
		return err
	}
	if seeded {
		log.Info("runtime settings seeded from YAML")
	}
	splitter, err := newSplitter(runtimeSettings.Engine)
	if err != nil {
		return err
	}
	runtimeCfg := app.NewRuntimeConfig(runtimeSettings, splitter)
	lidarrClient := &runtimeLidarrClient{
		settings: func() domain.Settings {
			settings, _ := runtimeCfg.Snapshot()
			return settings
		},
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	importService := &app.ImportService{
		Store:  store,
		Client: lidarrClient,
		Log:    log,
	}

	scanCtx := func(c context.Context, dir string) {
		settings, _ := runtimeCfg.Snapshot()
		_, created, scanErr := app.ScanDirWithPreference(c, dir, store, settings.Engine, os.ReadFile, listDirEntries, settings.PreferFLACCue)
		if scanErr != nil {
			if errors.Is(scanErr, domain.ErrImageNotFound) {
				log.Debug("scan skipped", "dir", dir, "reason", scanErr.Error())
				return
			}
			log.Warn("scan dir failed", "dir", dir, "error", scanErr.Error())
			return
		}
		if created {
			log.Info("job enqueued from scan", "dir", dir)
		}
	}

	var wg sync.WaitGroup
	fatal := make(chan error, 1)
	defer func() {
		cancel()
		wg.Wait()
	}()

	mediaCounts := &app.MediaRefreshCounter{}
	webhookDeliveries := &app.WebhookDeliveries{}
	pcmMismatches := &app.PCMMismatchCounter{}
	audioMetadata := metaflac.New(&execRunner{}, "metaflac")
	wavMetadata := wavduration.New(log)
	preflight := &app.Preflight{Probe: fsadapter.NewFileSafetyProbe(), Log: log}
	worker := &app.Worker{
		Store:          store,
		SampleSplitter: flacsplit.New(&execRunner{}, "flac"),
		PCM:            pcm.New("flac"),
		PCMMismatches:  pcmMismatches,
		Encoder:        audioMetadata,
		Transcoder:     ffmpeg.New(&execRunner{}, "ffmpeg"),
		Inspector:      audioMetadata,
		WAVInspector:   wavMetadata,
		Tagger:         audioMetadata,
		Preflight:      preflight,
		ReadFile:       os.ReadFile,
		Runtime:        runtimeCfg,
		Importer:       importService,
		Events: &app.Events{
			Webhook:    notify.Webhook{Client: &http.Client{Timeout: 5 * time.Second}, Log: log},
			Plex:       notify.Plex{Client: &http.Client{Timeout: 5 * time.Second}, Log: log},
			Jellyfin:   notify.Jellyfin{Client: &http.Client{Timeout: 10 * time.Second}, Log: log},
			Navidrome:  notify.Navidrome{Client: &http.Client{Timeout: 10 * time.Second}, Log: log},
			Deliveries: webhookDeliveries,
			Counts:     mediaCounts,
			Log:        log,
		},
		Log: log,
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		runSupervised(ctx, cancel, fatal, "worker", worker.Run)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runImportPoller(ctx, runtimeCfg, importService, log)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		settings, _ := runtimeCfg.Snapshot()
		_, _ = importService.ResumeRequestedImports(ctx, settings)
	}()

	queuePoller := &app.QueuePoller{
		Reader: lidarrClient,
		Enqueue: func(c context.Context, dir string) (domain.Job, bool, error) {
			settings, _ := runtimeCfg.Snapshot()
			return app.ScanDirWithPreference(c, dir, store, settings.Engine, os.ReadFile, listDirEntries, settings.PreferFLACCue)
		},
		Log: log,
	}
	queuePoller.SetConfigured(runtimeSettings.LidarrQueuePollInterval())
	wg.Add(1)
	go func() {
		defer wg.Done()
		runQueuePoller(ctx, runtimeCfg, queuePoller, log)
	}()

	watchers := newWatcherController(ctx, func(dir string) { scanCtx(ctx, dir) }, log)
	if err := watchers.Restart(runtimeSettings.WatchDirs); err != nil {
		return err
	}
	defer func() { cancel(); watchers.Stop() }()

	addr := cfg.HTTPAddr
	if addr == "" {
		addr = ":8787"
	}
	sessionSecret, err := auth.LoadOrCreateSessionSecret(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("session secret: %w", err)
	}
	api := httpapi.New(httpapi.Deps{
		Context:       ctx,
		Jobs:          store,
		Settings:      settingsStore,
		Version:       version,
		SessionSecret: sessionSecret,
		CookieSecure:  cfg.CookieSecure,
		RuntimeSettings: func() domain.Settings {
			settings, _ := runtimeCfg.Snapshot()
			return settings
		},
		QueuePollStatus:    queuePoller.Status,
		MediaRefreshCounts: mediaCounts.Snapshot,
		PCMMismatches:      pcmMismatches.Load,
		WebhookDeliveries:  webhookDeliveries.Snapshot,
		WebhookFailures:    webhookDeliveries.Failures,
		ApplySettings: func(_ context.Context, next domain.Settings) error {
			nextSplitter, err := newSplitter(next.Engine)
			if err != nil {
				return err
			}
			current, _ := runtimeCfg.Snapshot()
			if !slices.Equal(current.WatchDirs, next.WatchDirs) {
				if err := watchers.Restart(next.WatchDirs); err != nil {
					return err
				}
			}
			runtimeCfg.Apply(next, nextSplitter)
			queuePoller.SetConfigured(next.LidarrQueuePollInterval())
			log.Info("runtime settings applied",
				"engine", next.Engine,
				"watch_dirs", len(next.WatchDirs),
				"in_place", next.InPlace,
			)
			return nil
		},
		CreateJob: func(c context.Context, path string) (domain.Job, bool, error) {
			settings, _ := runtimeCfg.Snapshot()
			return app.ScanDirWithPreference(c, path, store, settings.Engine, os.ReadFile, listDirEntries, settings.PreferFLACCue)
		},
		RequestImport: func(c context.Context, jobID string) (domain.Job, error) {
			settings, _ := runtimeCfg.Snapshot()
			return importService.RequestImportForJob(c, jobID, settings)
		},
		ScanWatch: func(c context.Context) error {
			settings, _ := runtimeCfg.Snapshot()
			return app.ScanAll(c, settings.WatchDirs, fsadapter.DefaultScanDepth, func(dir string) error {
				scanCtx(c, dir)
				return nil
			})
		},
		CheckShntool: func(c context.Context) error {
			return shntool.New(&execRunner{}, "shntool").Available(c)
		},
		TestLidarr: func(c context.Context, rawURL, apiKey string) (string, error) {
			client := lidarr.Client{
				BaseURL:    rawURL,
				APIKey:     apiKey,
				HTTPClient: &http.Client{Timeout: 10 * time.Second},
			}
			return client.Version(c)
		},
		TestJellyfin: func(c context.Context, rawURL, apiKey string) (string, error) {
			return notify.Jellyfin{Client: &http.Client{Timeout: 10 * time.Second}, Log: log}.Ping(c, rawURL, apiKey)
		},
		TestNavidrome: func(c context.Context, rawURL, username, password string) error {
			return notify.Navidrome{Client: &http.Client{Timeout: 10 * time.Second}, Log: log}.Ping(c, rawURL, username, password)
		},
		CheckMetaflac: func(c context.Context) error {
			if err := exec.CommandContext(c, "metaflac", "--version").Run(); err != nil {
				return fmt.Errorf("metaflac available: %w", err)
			}
			return nil
		},
	})
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Info("http listening", "addr", addr)
		runSupervised(ctx, cancel, fatal, "http server", func(context.Context) error {
			err := httpSrv.ListenAndServe()
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		})
	}()

	if len(runtimeSettings.WatchDirs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Info("startup scan", "dirs", runtimeSettings.WatchDirs)
			start := time.Now()
			if err := scanAll(ctx, runtimeSettings.WatchDirs, fsadapter.DefaultScanDepth, func(dir string) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				scanCtx(ctx, dir)
				return nil
			}); err != nil {
				log.Warn("startup scan failed", "error", err.Error())
			} else {
				log.Info("startup scan finished", "duration_ms", time.Since(start).Milliseconds())
			}
		}()
	} else {
		log.Warn("no watch_dirs configured; filesystem watcher disabled")
	}

	log.Info("cuearr serve ready")
	<-ctx.Done()
	log.Info("cuearr serve shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	watchers.Stop()
	api.WaitScans()

	wg.Wait()
	log.Info("cuearr serve stopped")
	select {
	case err := <-fatal:
		return err
	default:
		return nil
	}
}

func runSupervised(ctx context.Context, cancel context.CancelFunc, fatal chan<- error, name string, run func(context.Context) error) {
	err := run(ctx)
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		err = errors.New("exited unexpectedly")
	}
	select {
	case fatal <- fmt.Errorf("%s: %w", name, err):
	default:
	}
	cancel()
}

func newSplitter(engine string) (ports.Splitter, error) {
	switch engine {
	case "native":
		return native.New(), nil
	case "shntool", "":
		return shntool.New(&execRunner{}, "shntool"), nil
	default:
		return nil, fmt.Errorf("unknown engine %q", engine)
	}
}

type watcherController struct {
	rootCtx context.Context
	onDir   func(string)
	log     *slog.Logger
	mu      sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func newWatcherController(rootCtx context.Context, onDir func(string), log *slog.Logger) *watcherController {
	return &watcherController{rootCtx: rootCtx, onDir: onDir, log: log}
}

func (c *watcherController) Restart(dirs []string) error {
	start := time.Now()
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("watch directory %q: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("watch path %q is not a directory", dir)
		}
	}

	var watcher *fsadapter.Watcher
	var err error
	if len(dirs) > 0 {
		watcher, err = fsadapter.NewWatcher(dirs, func(dir string) error {
			c.onDir(dir)
			return nil
		}, c.log)
		if err != nil {
			return err
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
	if watcher != nil {
		watchCtx, cancel := context.WithCancel(c.rootCtx)
		c.cancel = cancel
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			if err := watcher.Start(watchCtx); err != nil && !errors.Is(err, context.Canceled) {
				c.log.Error("watcher exited", "error", err.Error())
			}
		}()
	}
	c.log.Info("watcher configuration applied",
		"watch_dirs", len(dirs),
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return nil
}

func (c *watcherController) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
}

func (c *watcherController) stopLocked() {
	if c.cancel == nil {
		return
	}
	c.cancel()
	c.wg.Wait()
	c.cancel = nil
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (stdout, stderr string, exitCode int, err error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	exitCode = 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return outBuf.String(), errBuf.String(), -1, runErr
		}
	}
	return outBuf.String(), errBuf.String(), exitCode, nil
}

func listDirEntries(path string) ([]domain.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]domain.DirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, domain.DirEntry{Name: e.Name()})
	}
	return out, nil
}

type runtimeLidarrClient struct {
	settings   func() domain.Settings
	httpClient *http.Client
}

func (c *runtimeLidarrClient) Ping(ctx context.Context) error {
	return c.client().Ping(ctx)
}

func (c *runtimeLidarrClient) RequestImport(ctx context.Context, albumPath string) error {
	return c.client().RequestImport(ctx, albumPath)
}

func (c *runtimeLidarrClient) StartImport(ctx context.Context, albumPath string) (int, error) {
	return c.client().StartImport(ctx, albumPath)
}

func (c *runtimeLidarrClient) AwaitImport(ctx context.Context, commandID int, timeout time.Duration) error {
	return c.client().AwaitImport(ctx, commandID, timeout)
}

func (c *runtimeLidarrClient) Queue(ctx context.Context) ([]ports.LidarrQueueItem, error) {
	return c.client().Queue(ctx)
}

func (c *runtimeLidarrClient) client() lidarr.Client {
	settings := c.settings()
	return lidarr.Client{
		BaseURL:     settings.LidarrURL,
		APIKey:      settings.LidarrAPIKey,
		HTTPClient:  c.httpClient,
		PathMap:     settings.LidarrPathMap,
		PollTimeout: settings.CommandTimeout(),
	}
}

func durationFromSeconds(seconds int) (time.Duration, error) {
	if seconds <= 0 {
		return 0, fmt.Errorf("must be greater than zero")
	}
	duration := time.Duration(seconds) * time.Second
	if duration <= 0 || duration/time.Second != time.Duration(seconds) {
		return 0, fmt.Errorf("%d seconds exceeds supported duration", seconds)
	}
	return duration, nil
}

func runImportPoller(
	ctx context.Context,
	runtimeCfg *app.RuntimeConfig,
	importer *app.ImportService,
	log *slog.Logger,
) {
	started := time.Now()
	polls := 0
	defer func() {
		log.Info("Lidarr import poller stopped",
			"polls", polls,
			"total_ms", time.Since(started).Milliseconds(),
		)
	}()
	log.Info("Lidarr import poller started")
	for {
		settings, ready := waitForImportPoll(ctx, runtimeCfg, func(seconds int) time.Duration {
			interval, err := durationFromSeconds(seconds)
			if err != nil {
				log.Error("invalid Lidarr import poll interval",
					"seconds", seconds,
					"error", err.Error(),
				)
				return 0
			}
			return interval
		})
		if !ready {
			return
		}
		polls++
		if _, err := importer.PollPendingImports(ctx, settings); err != nil {
			log.Error("Lidarr import poll failed", "error", err.Error())
		}
	}
}

func waitForImportPoll(
	ctx context.Context,
	runtimeCfg *app.RuntimeConfig,
	intervalFor func(int) time.Duration,
) (domain.Settings, bool) {
	return waitForInterval(ctx, runtimeCfg, func(s domain.Settings) int { return s.LidarrPollIntervalSec }, intervalFor)
}

// runQueuePoller reads Lidarr's queue on lidarr_queue_poll_interval_sec. It is
// idle while the interval is 0 or Lidarr is not configured, and wakes on any
// settings change.
func runQueuePoller(
	ctx context.Context,
	runtimeCfg *app.RuntimeConfig,
	poller *app.QueuePoller,
	log *slog.Logger,
) {
	started := time.Now()
	polls := 0
	defer func() {
		log.Info("Lidarr queue poller stopped",
			"polls", polls,
			"total_ms", time.Since(started).Milliseconds(),
		)
	}()
	log.Info("Lidarr queue poller started")
	for {
		settings, ready := waitForInterval(ctx, runtimeCfg,
			func(s domain.Settings) int { return s.LidarrQueuePollInterval() },
			func(seconds int) time.Duration { return time.Duration(seconds) * time.Second },
		)
		if !ready {
			return
		}
		if settings.LidarrURL == "" || settings.LidarrAPIKey == "" {
			log.Debug("Lidarr queue poll skipped", "reason", "lidarr url or api key empty")
			continue
		}
		polls++
		_, _ = poller.PollOnce(ctx, settings)
	}
}

func waitForInterval(
	ctx context.Context,
	runtimeCfg *app.RuntimeConfig,
	secondsOf func(domain.Settings) int,
	intervalFor func(int) time.Duration,
) (domain.Settings, bool) {
	for {
		settings, _, changed := runtimeCfg.SnapshotWithChanges()
		interval := time.Duration(0)
		if seconds := secondsOf(settings); seconds > 0 {
			interval = intervalFor(seconds)
		}
		if interval <= 0 {
			select {
			case <-ctx.Done():
				return domain.Settings{}, false
			case <-changed:
				continue
			}
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			stopTimer(timer)
			return domain.Settings{}, false
		case <-changed:
			stopTimer(timer)
		case <-timer.C:
			return settings, true
		}
	}
}

func stopTimer(timer *time.Timer) {
	if timer.Stop() {
		return
	}
	select {
	case <-timer.C:
	default:
	}
}
