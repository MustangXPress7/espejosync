package main

import (
	"crypto/tls"
	"embed"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"espejosync/internal/admincli"
	"espejosync/internal/db"
	"espejosync/internal/server"
	"espejosync/internal/tray"

	"gopkg.in/natefinch/lumberjack.v2"
	"gopkg.in/yaml.v3"
)

//go:embed web
var webFS embed.FS

// setupLogging configures the default slog logger. Text output by default;
// set LOG_FORMAT=json for machine-readable logs. LOG_LEVEL=debug enables
// verbose diagnostics.
func setupLogging() {
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(os.Getenv("LOG_FORMAT"), "json") {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}

func main() {
	setupLogging()

	// Subcomando de solo lectura: inspeccionar la DB sin levantar el servidor.
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		os.Exit(admincli.Run(os.Args[2:]))
	}

	configFile := flag.String("config", "config.yaml", "Path to config file")
	host := flag.String("host", "", "Server host (overrides config)")
	port := flag.Int("port", 0, "Server port (overrides config)")
	storage := flag.String("storage", "", "Storage root path (overrides config)")
	database := flag.String("db", "", "Database path (overrides config)")
	dataRoot := flag.String("data-root", "", "Data root directory (default: folder beside exe)")
	logDir := flag.String("log-dir", "", "Log directory (default: <data-root>/logs)")
	headless := flag.Bool("headless", false, "Run without opening the browser (server mode)")
	minimized := flag.Bool("minimized", false, "Start without the browser pop-up (tray/autostart mode)")
	console := flag.Bool("console", false, "Attach the console for diagnostics (release GUI build)")
	flag.Parse()

	// The release GUI build starts without a console. --console reattaches it
	// for diagnostics; a development build already owns one. The result decides
	// whether slog also mirrors to stdout (the rotating file logger is always
	// active, under <data-root>/logs/).
	hasConsole := consoleAttach(*console)

	var config server.Config

	data, err := os.ReadFile(*configFile)
	if err != nil {
		if os.IsNotExist(err) {
			slog.Info("config file not found, using defaults", "path", *configFile)
		} else {
			slog.Error("failed to read config file", "path", *configFile, "error", err)
			os.Exit(1)
		}
	} else {
		if err := yaml.Unmarshal(data, &config); err != nil {
			slog.Error("failed to parse config file", "error", err)
			os.Exit(1)
		}
	}

	if *host != "" {
		config.Server.Host = *host
	}
	if *port != 0 {
		config.Server.Port = *port
	}
	if *storage != "" {
		config.Storage.RootPath = *storage
	}
	if *database != "" {
		config.Database.Path = *database
	}

	if config.Server.Host == "" {
		config.Server.Host = "0.0.0.0"
	}
	if config.Server.Host == "127.0.0.1" || strings.EqualFold(config.Server.Host, "localhost") {
		slog.Warn("server bound to loopback only (" + config.Server.Host + "): other PCs on the LAN cannot connect — LAN share mode requires 0.0.0.0")
	}
	if config.Server.Port == 0 {
		config.Server.Port = 9595
	}
	// Resolve data_root: CLI flag → settings KV server_data_dir → folder beside exe.
	// 24.15-10 (G-24.15-4B): exeDir comes from os.Executable() — never
	// argv[0] or the cwd — so every invocation style (double-click, full
	// path, .\espejosync.exe in console, bare name on PATH) lands on the same
	// root and DB. The setting is read from the real DB of that root
	// (<exeDir>/database/espejosync.db, or the --db path when given), never
	// from a pre-resolution handle. --db/--storage semantics are unchanged:
	// the resolved root still wins below. Do not "fix" this back to cwd.
	exeDir := ""
	if exePath, exeErr := os.Executable(); exeErr == nil {
		exeDir = filepath.Dir(exePath)
	}
	// 24.16-01 (chicken-and-egg): from a packaged install the settings DB
	// must be opened in the platform root BEFORE it is resolved below —
	// opening <exeDir>/database/... first would create the DB inside the
	// .app bundle (Contents/MacOS) on first run and break its signature.
	// PlatformDataRoot returns "" for flat binaries, keeping beside-exe.
	settingsDir := exeDir
	if platformRoot := server.PlatformDataRoot(exeDir); platformRoot != "" {
		settingsDir = platformRoot
	}
	var settingsDB *db.Database
	if *dataRoot == "" && (exeDir != "" || *database != "") {
		settingsPath := filepath.Join(settingsDir, "database", "espejosync.db")
		if *database != "" {
			settingsPath = *database
		}
		if handle, dhErr := db.New(settingsPath); dhErr == nil {
			settingsDB = handle
		}
	}
	resolvedDataRoot, drErr := server.ResolveDataRoot(*dataRoot, settingsDB, exeDir)
	if settingsDB != nil {
		_ = settingsDB.Close()
	}
	if drErr != nil {
		slog.Error("failed to resolve data root", "error", drErr)
		os.Exit(1)
	}

	// Canonicalize data_root via filepath.Abs
	if abs, err := filepath.Abs(resolvedDataRoot); err == nil {
		resolvedDataRoot = abs
	}

	// Create all subdirectories under data_root: database/, storage/, logs/, temp/
	for _, sub := range []string{"database", "storage", "logs", "temp"} {
		if err := os.MkdirAll(filepath.Join(resolvedDataRoot, sub), 0o755); err != nil {
			slog.Error("failed to create data subdirectory", "subdir", sub, "error", err)
			os.Exit(1)
		}
	}

	// Persist data_root to settings KV as server_data_dir (restart-required pattern)
	realDB, dbErr := db.New(filepath.Join(resolvedDataRoot, "database", "espejosync.db"))
	if dbErr == nil {
		_ = realDB.SetSetting("server_data_dir", resolvedDataRoot)
		_ = realDB.Close()
	}

	// Set config paths from data_root
	config.Database.Path = filepath.Join(resolvedDataRoot, "database", "espejosync.db")
	config.Storage.RootPath = filepath.Join(resolvedDataRoot, "storage")

	// Re-init logging with rotation under <data-root>/logs/
	retention := 30
	tmpDB2, dbErr2 := db.New(config.Database.Path)
	if dbErr2 == nil {
		if rv, gerr := tmpDB2.GetSetting("log_retention_days"); gerr == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(rv)); perr == nil && n > 0 {
				retention = n
			}
		}
		_ = tmpDB2.Close()
	}

	if err := os.MkdirAll(filepath.Join(resolvedDataRoot, "logs"), 0755); err != nil {
		slog.Warn("failed to create logs directory", "error", err, "path", resolvedDataRoot)
	}

	// Determine log directory: --log-dir flag overrides <data-root>/logs
	resolvedLogDir := filepath.Join(resolvedDataRoot, "logs")
	if *logDir != "" {
		if abs, err := filepath.Abs(*logDir); err == nil {
			resolvedLogDir = abs
		} else {
			resolvedLogDir = *logDir
		}
	}
	if err := os.MkdirAll(resolvedLogDir, 0755); err != nil {
		slog.Warn("failed to create logs directory", "error", err, "path", resolvedLogDir)
	}

	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}
	lj := &lumberjack.Logger{
		Filename:   filepath.Join(resolvedLogDir, "espejosync.log"),
		MaxSize:    10,
		MaxBackups: 5,
		MaxAge:     retention,
		Compress:   true,
	}
	// slog always writes to the rotating file under <data-root>/logs/. stdout
	// is only added for development builds or when --console reopened it; a
	// release GUI build without --console must not depend on a terminal.
	var writer io.Writer = lj
	if hasConsole {
		writer = io.MultiWriter(os.Stdout, lj)
	}
	var handler slog.Handler
	if strings.EqualFold(os.Getenv("LOG_FORMAT"), "json") {
		handler = slog.NewJSONHandler(writer, opts)
	} else {
		handler = slog.NewTextHandler(writer, opts)
	}
	slog.SetDefault(slog.New(handler))
	slog.Info("logging initialized", "data_dir", resolvedDataRoot, "log_dir", resolvedLogDir, "retention_days", retention)

	config.LogDir = resolvedLogDir

	srv, err := server.New(config, webFS)
	if err != nil {
		slog.Error("failed to create server", "error", err)
		os.Exit(1)
	}
	// Salir from the tray stops the server; other exit paths use the same
	// idempotent closure so Stop() is never called twice (it closes a channel).
	stopped := false
	stopServer := func() error {
		if stopped {
			return nil
		}
		stopped = true
		return srv.Stop()
	}
	defer stopServer()

	// Graceful shutdown on SIGINT/SIGTERM (Docker stop, Ctrl+C, kill). Without
	// this, a headless/Linux/macOS process exits abruptly and skips cleanup.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		select {
		case <-sigCh:
			slog.Info("signal received, shutting down gracefully")
			_ = stopServer()
			os.Exit(0)
		}
	}()

	// Diagnóstico de red al inicio (no intenta modificar el firewall automáticamente)
	if runtime.GOOS == "windows" {
		slog.Info("host diagnostics",
			"os", "windows",
			"elevated", isElevated(),
			"network_profile", getWindowsNetworkProfile(),
			"firewall_rules", checkFirewallRulesExist())
	}

	fmt.Println("╔═══════════════════════════════════════════╗")
	fmt.Printf("║%-43s║\n", "           EspejoSync "+server.Version)
	fmt.Println("║   File sync for creative teams            ║")
	fmt.Println("╚═══════════════════════════════════════════╝")
	fmt.Println()

	healthURL := strings.TrimRight(srv.DashboardURL(), "/") + "/api/health"

	// Single-instance guard: probe before starting our own server. A 200 means
	// another EspejoSync already owns this port, so open its dashboard and exit
	// instead of binding a second server on a different port (Q24-02, T-24-03).
	// When TLS is enabled the local server uses a self-signed cert, so the
	// localhost probe must skip cert verification (this is a local-only probe).
	probeClient := &http.Client{
		Timeout: 500 * time.Millisecond,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // localhost-only health probe
		},
	}
	alreadyRunning := false
	if resp, err := probeClient.Get(healthURL); err == nil {
		alreadyRunning = resp.StatusCode == http.StatusOK
		resp.Body.Close()
	}
	if alreadyRunning {
		slog.Info("another instance is already serving; opening its dashboard and exiting")
		if !srv.IsHeadlessMode(*headless) && !*minimized {
			if err := openBrowser(srv.DashboardURL()); err != nil {
				slog.Warn("failed to open browser", "error", err)
			}
		}
		return
	}

	// Start server in background; wait for health check before opening browser
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start()
	}()

	// Wait for /api/health to return 200 (all subsystems ready)
	for i := 0; i < 60; i++ { // up to 30s
		resp, err := probeClient.Get(healthURL)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(500 * time.Millisecond)
	}

	// --minimized (autostart) and --headless both suppress the startup pop-up.
	if srv.IsHeadlessMode(*headless) || *minimized {
		slog.Info("browser not opened", "headless", *headless, "minimized", *minimized)
		slog.Info("dashboard ready", "url", srv.DashboardURL())
	} else {
		url := srv.DashboardURL()
		slog.Info("opening browser", "url", url)
		if err := openBrowser(url); err != nil {
			slog.Warn("failed to open browser", "error", err)
		}
	}

	// On Windows the tray owns the main thread: closing the browser tab does
	// not stop the process. Only "Salir" calls stopServer and leaves the loop.
	if (runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin") && !*headless {
		if err := tray.Run(srv, srv.DashboardURL(), *minimized, webFS); err != nil {
			slog.Error("tray stopped with error", "error", err)
		}
		return
	}

	// Wait for server to stop
	if err := <-errCh; err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}

// openBrowser is the single place that hands the dashboard URL to the OS.
func openBrowser(url string) error {
	switch runtime.GOOS {
	case "linux":
		return exec.Command("xdg-open", url).Start()
	case "windows":
		// `rundll32 url.dll,FileProtocolHandler` is unreliable when launched
		// from a console or an HKCU Run entry. `cmd /c start` is the robust
		// way to hand the URL to the default browser.
		return exec.Command("cmd", "/c", "start", "", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return fmt.Errorf("unsupported platform")
	}
}

func isElevated() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	cmd := exec.Command("net", "session")
	return cmd.Run() == nil
}

func getWindowsNetworkProfile() string {
	if runtime.GOOS != "windows" {
		return "unknown"
	}
	cmd := exec.Command("netsh", "advfirewall", "show", "currentprofile")
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	out := strings.ToLower(string(output))
	if strings.Contains(out, "private") {
		return "private"
	}
	if strings.Contains(out, "public") {
		return "public"
	}
	if strings.Contains(out, "domain") {
		return "domain"
	}
	return "unknown"
}

func checkFirewallRulesExist() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
		"name=EspejoSync", "verbose")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(output), "EspejoSync")
}
