package backend

import (
	"context"

	wails "github.com/wailsapp/wails/v2/pkg/runtime"
)

const Version = "1.11.2"

// localTestVersion is set by the linker for standalone local test builds.
var localTestVersion string

// App — главный объект приложения.
// Wails привязывает его методы к frontend через Bind().
type App struct {
	cancelBackground context.CancelFunc
	pings            pingPool
	ctx              context.Context
	bridge           *Bridge
	store            *Store
}

// NewApp создаёт App. Вызывается из main() до wails.Run().
func NewApp() *App {
	return &App{
		store: NewStore(),
	}
}

// ═══════════════════════════════════════════════════
// WAILS LIFECYCLE
// ═══════════════════════════════════════════════════

// Startup вызывается Wails после создания webview.
func (a *App) Startup(ctx context.Context) {
	a.ctx, a.cancelBackground = context.WithCancel(ctx)

	settings := a.store.LoadSettings()
	a.bridge = NewBridge(ctx, a.store, a.onBridgeEvent)
	SetExcludeSource(func() []ExcludeEntry { return a.store.LoadSettings().Excludes })
	SetRussiaDirectSource(func() bool { return a.store.LoadSettings().RussiaDirect })

	if localTestVersion == "" {
		if settings.AutoStart {
			a.SetAutoStart(true)
		}
		go cleanupLegacyWindowsAutostart()
		go cleanupOldUpdate()
		go a.watchUpdates()
	}

}

// Shutdown вызывается Wails при закрытии приложения.
func (a *App) Shutdown(ctx context.Context) {
	if a.cancelBackground != nil {
		a.cancelBackground()
	}
	a.pings.stop()
	if a.bridge != nil {
		a.bridge.Disconnect()
	}
}

// ═══════════════════════════════════════════════════
// WAILS BINDINGS
// ═══════════════════════════════════════════════════

func (a *App) Connect(params ConnectParams) error {
	return a.bridge.Connect(params)
}

func (a *App) Disconnect() (uint64, error) {
	return a.bridge.disconnectSession()
}

// GetTunnelView waits for any in-flight lifecycle operation. In particular,
// cleanup may fail after disconnecting, losing the normal RPC return value.
func (a *App) GetTunnelView() TunnelView {
	b := a.bridge
	b.lifecycle.Lock()
	defer b.lifecycle.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.running {
		return TunnelView{ID: b.session, State: "idle", Revision: b.view.Revision}
	}
	return b.view
}

func (a *App) IsRunning() bool {
	return a.bridge.IsRunning()
}

func (a *App) GetVersion() string {
	if localTestVersion != "" {
		return localTestVersion
	}
	return Version
}

// ═══════════════════════════════════════════════════
// PROFILES
// ═══════════════════════════════════════════════════

func (a *App) GetProfile(name string) (*ProfileData, error) {
	return a.store.LoadProfile(name)
}

func (a *App) SaveProfile(name string, p ProfileData) error {
	return a.store.SaveProfile(name, p)
}
func (a *App) CreateProfile(name string, p ProfileData) error {
	return a.store.changeProfile("", name, p, true)
}

func (a *App) EditProfile(previous, name string, p ProfileData) error {
	return a.store.writeProfile(previous, name, p)
}

func (a *App) DeleteProfile(name string) error {
	return a.store.DeleteProfile(name)
}

func (a *App) ListProfiles() (map[string]ProfileData, error) {
	return a.store.listProfiles()
}

// ═══════════════════════════════════════════════════
// SETTINGS
// ═══════════════════════════════════════════════════

func (a *App) GetAutoStart() bool {
	return a.store.LoadSettings().AutoStart
}

func (a *App) SetAutoStart(v bool) error {
	if err := setAutoStart(v); err != nil {
		return err
	}
	if err := a.store.updateSettings(func(s *AppSettings) { s.AutoStart = v }); err != nil {
		return err
	}
	return nil
}

func (a *App) GetObfsMode() string {
	return a.store.LoadSettings().ObfsMode
}

func (a *App) SetObfsMode(mode string) error {
	return a.store.updateSettings(func(s *AppSettings) { s.ObfsMode = mode })
}

func (a *App) GetObfsAccepted() bool {
	return a.store.LoadSettings().ObfsAccepted
}

func (a *App) SetObfsAccepted(v bool) error {
	return a.store.updateSettings(func(s *AppSettings) { s.ObfsAccepted = v })
}

// ═══════════════════════════════════════════════════
// EXCLUDES — что идёт мимо туннеля
// ═══════════════════════════════════════════════════

func (a *App) RuleStatus() string {
	if !wg.helperAlive() {
		return "Ошибка применения: helper завершился, переподключите UWDT"
	}
	wg.ruleMu.Lock()
	defer wg.ruleMu.Unlock()
	if wg.dnsWarning != "" {
		return wg.dnsWarning
	}
	if wg.ruleStatus != "" {
		return wg.ruleStatus
	}
	return "При следующем подключении"
}

// Capture ownership before scheduling asynchronous rule refreshes.
func (a *App) ruleLogger(prefix string) wgLogFunc {
	if b := a.bridge; b != nil {
		b.mu.Lock()
		id, running := b.session, b.running
		b.mu.Unlock()
		if running {
			return func(msg string) { b.emitSession(id, "log", "INFO", prefix+msg) }
		}
	}
	return func(msg string) { a.onBridgeEvent("log", "INFO", prefix+msg) }
}

func (a *App) RetryRules() {
	wg.RefreshExcludes(a.ruleLogger(""))
}

func (a *App) GetExcludes() []ExcludeEntry {
	ex := a.store.LoadSettings().Excludes
	if ex == nil {
		ex = []ExcludeEntry{}
	}
	return ex
}

// SetExcludes сохраняет список и, если туннель поднят, сразу применяет его.
func (a *App) SetExcludes(entries []ExcludeEntry) ([]ExcludeEntry, error) {
	clean, err := ValidateExcludes(entries)
	if err != nil {
		return nil, err
	}
	if err := a.store.updateSettings(func(s *AppSettings) { s.Excludes = clean }); err != nil {
		return nil, err
	}
	go wg.refreshTask(a.ruleLogger("[WG] "))()
	if clean == nil {
		clean = []ExcludeEntry{}
	}
	return clean, nil
}

// RussiaInfo — для переключателя «Россия напрямую».
type RussiaInfo struct {
	Enabled bool   `json:"enabled"`
	Count   int    `json:"count"`
	Updated string `json:"updated"` // дата списка
}

func (a *App) GetRussiaDirect() RussiaInfo {
	info := RussiaInfo{Enabled: a.store.LoadSettings().RussiaDirect}
	nets, _ := russiaSnapshot()
	info.Count = len(nets)
	info.Updated = russiaNetsDate()
	return info
}

func (a *App) SetRussiaDirect(v bool) (RussiaInfo, error) {
	if err := a.store.updateSettings(func(s *AppSettings) { s.RussiaDirect = v }); err != nil {
		return RussiaInfo{}, err
	}
	go wg.refreshTask(a.ruleLogger("[WG] "))()
	return a.GetRussiaDirect(), nil
}

// FetchSubscription скачивает подписку VPN и возвращает её серверы.
func (a *App) FetchSubscription(url string) (*Subscription, error) {
	return FetchSubscription(url)
}

// PingServers — задержка до серверов подписки в мс (-1 — не ответил).
func (a *App) PingServers(links []string) map[string]int {
	return a.pings.run(a.ctx, links)
}

func (a *App) CancelPings() { a.pings.stop() }

// ConnectXray подключает к серверу из подписки (ссылка vless://).
func (a *App) ConnectXray(link, name string) error {
	return a.bridge.ConnectXray(link, name)
}

// ASNames — названия компаний для номеров AS (подписи в окне исключений).
func (a *App) ASNames(asns []string) map[string]string {
	return ASNames(asns)
}

// CheckExclude возвращает нормализованное значение или текст ошибки — для подсказки в поле ввода.
func (a *App) CheckExclude(raw string) (string, error) {
	_, v, err := NormalizeExclude(raw)
	return v, err
}

func (a *App) CheckUpdate() *UpdateInfo {
	info, err := CheckUpdate(Version)
	if err != nil {
		return &UpdateInfo{Available: false}
	}
	return info
}

// ═══════════════════════════════════════════════════
// INTERNAL
// ═══════════════════════════════════════════════════

func (a *App) onBridgeEvent(name string, args ...any) {
	wails.EventsEmit(a.ctx, name, args...)
}
