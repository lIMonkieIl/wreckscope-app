// Package app is the Wails service facade: UDP, LAN HTTP, bindings, and lifecycle.
package app

import (
	"context"
	"embed"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wreckscope/internal/racefeed"
	"wreckscope/internal/settings"
	"wreckscope/internal/setup"
	"wreckscope/internal/update"
	"wreckscope/internal/wreckdb"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

const defaultUDPPort = 23123
const defaultHTTPPort = 8080

// App is the Wails backend service.
type App struct {
	ctx      context.Context
	wails    *application.App
	engine   *racefeed.Engine
	signal   chan struct{}
	udpPort  int
	httpPort int
	lan      bool
	assets   embed.FS

	httpServer *http.Server
	httpCancel context.CancelFunc
	httpMu     sync.Mutex
	cancel     context.CancelFunc
	stopOnce   sync.Once
	wg         sync.WaitGroup

	listenMu    sync.Mutex
	httpReady   bool
	udpReady    bool
	httpBindErr string
	udpBindErr  string

	updateMu   sync.Mutex
	lastUpdate update.Status

	// Shared Snapshot fan-out: one marshal → desktop Streams + LAN SSE.
	frameMu     sync.Mutex
	latestFrame []byte
	streamMu    sync.Mutex
	streams     map[*application.StreamConn]struct{}
	sseMu       sync.Mutex
	sseWake     map[chan struct{}]struct{}

	// Device-view tray (WR-72): present only while lanEnabled.
	uiMu       sync.Mutex
	mainWindow *application.WebviewWindow
	tray       *application.SystemTray
	trayMu     sync.Mutex
	trayIcon   []byte
	quitting   atomic.Bool
	medicsFlushAt time.Time
	// settingsReady gates window-geometry disk writes until ServiceStartup has loaded settings.json.
	settingsReady atomic.Bool

	// Taskbar/tray urgent badge (WR-82).
	dock        *dock.DockService
	badgeMu     sync.Mutex
	urgentCount int

	// Persistent track auto-learn (WR-73) → %AppData%\WreckScope\wreckscope.db
	trackLearn *wreckdb.Learner
}

func New(assets embed.FS) *App {
	a := &App{
		engine:   racefeed.New(),
		signal:   make(chan struct{}, 1),
		udpPort:  defaultUDPPort,
		httpPort: defaultHTTPPort,
		lan:      false, // Device view opt-in (WR-71)
		assets:   assets,
		streams:  map[*application.StreamConn]struct{}{},
		sseWake:  map[chan struct{}]struct{}{},
	}
	return a
}

func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.wails = application.Get()
	runCtx, cancel := context.WithCancel(ctx)
	a.ctx = runCtx
	a.cancel = cancel
	a.initBroadcast()
	a.registerTelemetryStream()

	path, err := settings.Path()
	if err != nil {
		log.Printf("Find settings file: %v", err)
	} else if saved, err := settings.Load(path); err == nil {
		_, _ = a.engine.ApplySettings(saved, nil)
		// Incomplete first-run: keep brand appearance so leftover AppData smoke
		// themes (e.g. pine/light) cannot masquerade as product defaults.
		if !saved.SetupCompleted {
			cur := a.engine.Settings()
			if cur.Theme != "wreckscope" || cur.Mode != "system" {
				cur.Theme, cur.Mode = "wreckscope", "system"
				if _, err := a.persistSettings(cur); err != nil {
					log.Printf("Reset first-run appearance: %v", err)
				}
			}
		}
	} else if os.IsNotExist(err) {
		// First run: seed AppData with brand defaults (wreckscope + system).
		if saveErr := settings.Save(path, a.engine.Settings()); saveErr != nil {
			log.Printf("Seed settings: %v", saveErr)
		}
	} else {
		log.Printf("Load settings: %v", err)
	}
	a.migrateLegacyTelemetryPath()
	if err := update.ClearStaged(); err != nil {
		log.Printf("Clear staged updates: %v", err)
	}
	a.openTrackLearn()

	a.lan = a.engine.Settings().LanEnabled

	a.wg.Add(4)
	go func() {
		defer a.wg.Done()
		a.listenUDP(runCtx)
	}()
	go func() {
		defer a.wg.Done()
		a.demoLoop(runCtx)
	}()
	go func() {
		defer a.wg.Done()
		a.emitLoop(runCtx)
	}()
	go func() {
		defer a.wg.Done()
		a.learnLoop(runCtx)
	}()
	if a.lan {
		a.startLAN(runCtx)
		a.syncTrayWithLAN()
	}
	a.markSettingsReady()
	go a.quietUpdateCheck()
	return nil
}

// StopBackground cancels UDP/LAN/demo/emit loops (idempotent).
// Call from WindowClosing so listeners release before process exit.
//
//wails:ignore
func (a *App) StopBackground() {
	a.stopOnce.Do(func() {
		if a.cancel != nil {
			a.cancel()
		}
	})
}

func (a *App) ServiceShutdown() error {
	a.quitting.Store(true)
	a.destroyTray()
	a.flushMedics(true)
	a.StopBackground()
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	if a.trackLearn != nil {
		if err := a.trackLearn.Close(); err != nil {
			log.Printf("Close wreckscope.db: %v", err)
		}
		a.trackLearn = nil
	}
	return nil
}

// flushMedics writes settings when the medic roster/lastSeen is dirty.
// force skips the throttle (toggle / shutdown).
func (a *App) flushMedics(force bool) {
	if !a.engine.MedicsDirty() {
		return
	}
	if !force && !a.medicsFlushAt.IsZero() && time.Since(a.medicsFlushAt) < 5*time.Second {
		return
	}
	a.medicsFlushAt = time.Now()
	_, _ = a.persistSettings(a.engine.Settings())
}

func (a *App) notify() {
	select {
	case a.signal <- struct{}{}:
	default:
	}
}

func (a *App) setUDPListen(ok bool, errMsg string) {
	a.listenMu.Lock()
	a.udpReady = ok
	a.udpBindErr = errMsg
	a.listenMu.Unlock()
	a.refreshBindMessage()
}

func (a *App) setHTTPListen(ok bool, errMsg string) {
	a.listenMu.Lock()
	a.httpReady = ok
	a.httpBindErr = errMsg
	a.listenMu.Unlock()
	a.refreshBindMessage()
}

func (a *App) httpListening() bool {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	return a.httpReady
}

func (a *App) refreshBindMessage() {
	a.listenMu.Lock()
	udpErr, httpErr := a.udpBindErr, a.httpBindErr
	a.listenMu.Unlock()
	switch {
	case udpErr != "" && httpErr != "":
		a.engine.SetMessage(udpErr + " · " + httpErr)
	case udpErr != "":
		a.engine.SetMessage(udpErr)
	case httpErr != "":
		a.engine.SetMessage(httpErr)
	default:
		a.engine.SetMessage("")
	}
	a.notify()
}

func (a *App) Snapshot() racefeed.Snapshot {
	return a.engine.Snapshot()
}

// ToggleMedic assigns or clears a medic slot (PC + LAN; no cap). Persists roster.
func (a *App) ToggleMedic(slot int) []int {
	medics := a.engine.ToggleMedic(slot)
	a.flushMedics(true)
	a.notify()
	return medics
}

// UnmarkMedic removes a medic by player name (Settings list). Persists roster.
func (a *App) UnmarkMedic(name string) []int {
	medics := a.engine.UnmarkMedic(name)
	a.flushMedics(true)
	a.notify()
	return medics
}

// demoFeaturesEnabled: `dev` build tag or non-production (debug) Wails build. Off in release.
func (a *App) demoFeaturesEnabled() bool {
	if buildAllowsDemo() {
		return true
	}
	if a.wails == nil {
		return false
	}
	return a.wails.Env.Info().Debug
}

// SetMode switches live/demo. Demo rejected outside development builds.
func (a *App) SetMode(mode string) error {
	if mode != "demo" && mode != "live" {
		return errInvalidMode
	}
	if mode == "demo" && !a.demoFeaturesEnabled() {
		return errInvalidMode
	}
	a.engine.SetMode(mode)
	a.notify()
	return nil
}

func (a *App) GetSettings() settings.Settings {
	return a.engine.Settings()
}

// SaveSettings persists shared settings. Empty telemetryConfigPath / setupCompleted
// keep current values (UI forms omit them). LanEnabled is owned by SetLanEnabled.
func (a *App) SaveSettings(prefs settings.Settings) (settings.Settings, error) {
	current := a.engine.Settings()
	wasTray := a.shouldTray()
	if strings.TrimSpace(prefs.TelemetryConfigPath) == "" {
		prefs.TelemetryConfigPath = current.TelemetryConfigPath
	}
	prefs.SetupCompleted = current.SetupCompleted
	prefs.LanEnabled = current.LanEnabled
	// Medic roster is owned by ToggleMedic / UnmarkMedic, not Settings form patches.
	prefs.Medics = current.Medics
	// Window geometry is owned by move/resize/close handlers.
	prefs.Window = current.Window
	saved, err := a.persistSettings(prefs)
	if err != nil {
		return saved, err
	}
	a.syncTrayWithLAN()
	if wasTray && !a.shouldTray() {
		a.showMainWindow()
	}
	return saved, nil
}

func (a *App) SaveAppearance(theme, mode string) (settings.Settings, error) {
	current := a.engine.Settings()
	current.Theme = theme
	current.Mode = mode
	return a.persistSettings(current)
}

// SetupStatus: first-run + telemetry probe. needsWizard == !setupCompleted.
func (a *App) SetupStatus() map[string]interface{} {
	status := a.ProbeTelemetry()
	completed := a.engine.Settings().SetupCompleted
	status["setupCompleted"] = completed
	status["needsWizard"] = !completed
	return status
}

func (a *App) CompleteSetup() (map[string]interface{}, error) {
	current := a.engine.Settings()
	current.SetupCompleted = true
	if _, err := a.persistSettings(current); err != nil {
		return a.SetupStatus(), err
	}
	return a.SetupStatus(), nil
}

// PhoneAccess: LAN phone URLs for the Device view QR. Full app, not view-only.
// Multiple phones may share the same URL/QR.
func (a *App) PhoneAccess() map[string]interface{} {
	addresses := []string{}
	listening := a.lan && a.httpListening()
	if listening {
		if address := setup.PhoneURL(a.httpPort); address != "" {
			addresses = append(addresses, address)
		}
	}
	out := map[string]interface{}{"lan": a.lan, "urls": addresses, "readOnly": false, "listening": listening}
	a.listenMu.Lock()
	httpErr := a.httpBindErr
	a.listenMu.Unlock()
	if !a.lan {
		return out
	}
	if !listening {
		if httpErr != "" {
			out["error"] = httpErr
		} else {
			out["error"] = "LAN dashboard is not listening"
		}
	} else if len(addresses) == 0 {
		out["error"] = "No primary private IPv4 address found."
	}
	return out
}

// SetLanEnabled opts Device/phone companion HTTP on or off and persists the flag.
func (a *App) SetLanEnabled(enabled bool) (map[string]interface{}, error) {
	current := a.engine.Settings()
	if current.LanEnabled != enabled {
		current.LanEnabled = enabled
		if _, err := a.persistSettings(current); err != nil {
			return a.PhoneAccess(), err
		}
	}
	a.lan = enabled
	if enabled {
		if a.ctx == nil {
			return a.PhoneAccess(), errNoAppContext
		}
		a.startLAN(a.ctx)
		a.syncTrayWithLAN()
	} else {
		a.stopLAN()
		a.syncTrayWithLAN()
		a.showMainWindow()
	}
	return a.PhoneAccess(), nil
}

func (a *App) TelemetryStatus() map[string]interface{} {
	return a.ProbeTelemetry()
}

func (a *App) telemetryStatus(path string, canAuto bool, errMsg string) map[string]interface{} {
	path = strings.TrimSpace(path)
	var validErr error
	if path != "" {
		validErr = setup.LooksLikeConfig(path)
	}
	valid := path != "" && validErr == nil
	ready := valid && setup.Ready(path, a.udpPort)
	if errMsg == "" && validErr != nil {
		errMsg = validErr.Error()
	}
	completed := a.engine.Settings().SetupCompleted
	return map[string]interface{}{
		"ready":          ready,
		"valid":          valid,
		"setupCompleted": completed,
		"needsWizard":    !completed,
		"canAuto":        canAuto,
		"hasBackup":      valid && setup.BackupExists(path),
		"path":           path,
		"error":          errMsg,
	}
}

// ProbeTelemetry reads the game config; does not require it already enabled.
func (a *App) ProbeTelemetry() map[string]interface{} {
	path, err := a.resolveTelemetryPath()
	if err != nil {
		_, autoErr := setup.ConfigPath()
		return a.telemetryStatus("", autoErr == nil, err.Error())
	}
	_, autoErr := setup.ConfigPath()
	return a.telemetryStatus(path, autoErr == nil, "")
}

// ProbeTelemetryAt checks a chosen config.json path without writing.
func (a *App) ProbeTelemetryAt(path string) map[string]interface{} {
	path = strings.TrimSpace(path)
	_, autoErr := setup.ConfigPath()
	if path == "" {
		return a.telemetryStatus("", autoErr == nil, "choose the game telemetry config.json")
	}
	return a.telemetryStatus(path, autoErr == nil, "")
}

// FindTelemetryConfig locates the game telemetry config.json (no write).
func (a *App) FindTelemetryConfig() map[string]interface{} {
	path, err := setup.ConfigPath()
	if err != nil {
		_, autoErr := setup.ConfigPath()
		return a.telemetryStatus("", autoErr == nil, err.Error())
	}
	return a.telemetryStatus(path, true, "")
}

// EnableTelemetry enables UDP on the auto-detected config path.
func (a *App) EnableTelemetry() (map[string]interface{}, error) {
	path, err := setup.ConfigPath()
	if err != nil {
		return a.telemetryStatus("", false, err.Error()), err
	}
	return a.EnableTelemetryAt(path)
}

// EnableTelemetryAt enables UDP on path and remembers it.
func (a *App) EnableTelemetryAt(path string) (map[string]interface{}, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errInvalidTelemetryPath
	}
	if err := setup.LooksLikeConfig(path); err != nil {
		return a.telemetryStatus(path, true, err.Error()), err
	}
	if setup.Ready(path, a.udpPort) {
		_ = a.rememberTelemetryPath(path)
		return a.telemetryStatus(path, true, ""), nil
	}
	if err := setup.EnableAt(path, a.udpPort); err != nil {
		return a.telemetryStatus(path, true, err.Error()), err
	}
	_ = a.rememberTelemetryPath(path)
	return a.telemetryStatus(path, true, ""), nil
}

// RestoreTelemetryBackup writes config_backup.wreckscope.json over config.json, then deletes the backup.
func (a *App) RestoreTelemetryBackup(path string) (map[string]interface{}, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = a.savedTelemetryPath()
	}
	if path == "" {
		resolved, err := a.resolveTelemetryPath()
		if err != nil {
			return a.telemetryStatus("", false, err.Error()), err
		}
		path = resolved
	}
	if err := setup.RestoreBackup(path); err != nil {
		return a.telemetryStatus(path, true, err.Error()), err
	}
	_ = a.rememberTelemetryPath(path)
	return a.telemetryStatus(path, true, ""), nil
}

// ResetTelemetrySetup clears the saved telemetry path. Leaves setupCompleted alone.
func (a *App) ResetTelemetrySetup() (map[string]interface{}, error) {
	if err := a.clearSavedTelemetryPath(); err != nil {
		return nil, err
	}
	status := a.ProbeTelemetry()
	status["ready"] = false
	return status, nil
}

func (a *App) BrowseTelemetryConfig() (string, error) {
	if a.wails == nil {
		return "", errNoAppContext
	}
	return a.wails.Dialog.OpenFile().
		SetTitle("Telemetry config.json").
		AddFilter("JSON (*.json)", "*.json").
		PromptForSingleSelection()
}
