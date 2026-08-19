package syncclient

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"novelreader/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
	"gorm.io/gorm"
)

const defaultIntervalMinutes = 15

// Service 是 Wails 暴露的同步客户端，同时持有单实例同步锁和后台调度生命周期。
type Service struct {
	holder  *storage.Holder
	client  *http.Client
	logger  *slog.Logger
	syncMu  sync.Mutex
	syncing atomic.Bool
	stop    chan struct{}
	done    chan struct{}
	app     *application.App
	ctx     context.Context
	cancel  context.CancelFunc
}

// AttachApp 在 Wails 创建后注入事件发送器，使后台同步也能通知当前窗口刷新配置。
func (s *Service) AttachApp(app *application.App) { s.app = app }

// New 创建同步客户端；Start 之前不会启动任何后台网络请求。
func New(holder *storage.Holder, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	serviceContext, cancel := context.WithCancel(context.Background())
	return &Service{
		holder: holder, client: &http.Client{Timeout: 10 * time.Minute}, logger: logger,
		stop: make(chan struct{}), done: make(chan struct{}), ctx: serviceContext, cancel: cancel,
	}
}

func (s *Service) db() *gorm.DB { return s.holder.Current().GORM }

// Start 启动分钟级调度检查；实际同步间隔由用户配置决定，不会每分钟都访问网络。
func (s *Service) Start() {
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.runScheduledSync()
			case <-s.stop:
				return
			}
		}
	}()
}

// Close 停止后台调度并取消正在执行的周期 HTTP，避免应用退出被网络超时阻塞。
func (s *Service) Close() {
	s.cancel()
	close(s.stop)
	<-s.done
}

// GetStatus 返回当前账户、自动同步配置和最近结果，不发起网络请求。
func (s *Service) GetStatus(ctx context.Context) (Status, error) {
	profile, err := s.loadProfile(ctx)
	if err != nil {
		return Status{}, err
	}
	return statusFromProfile(profile, s.syncing.Load()), nil
}

// GetPublicConfig 匿名读取服务端能力，注册关闭时客户端必须隐藏申请入口。
func (s *Service) GetPublicConfig(ctx context.Context, serverURL string) (PublicServerConfig, error) {
	baseURL, err := normaliseServerURL(serverURL)
	if err != nil {
		return PublicServerConfig{}, err
	}
	var config PublicServerConfig
	if err := s.doJSON(ctx, http.MethodGet, baseURL+"/v1/config/public", "", nil, &config); err != nil {
		return PublicServerConfig{}, err
	}
	return config, nil
}

// Connect 使用永久用户密钥验证身份；密钥只落在本地 SQLite，不经 Wails 状态对象返回前端。
func (s *Service) Connect(ctx context.Context, serverURL string, userKey string) (Status, error) {
	baseURL, err := normaliseServerURL(serverURL)
	if err != nil {
		return Status{}, err
	}
	userKey = strings.TrimSpace(userKey)
	if userKey == "" {
		return Status{}, errors.New("user key is required")
	}
	account, config, err := s.verifyAccount(ctx, baseURL, userKey)
	if err != nil {
		return Status{}, err
	}
	profile := profileForAccount(baseURL, userKey, account, config)
	if err := s.db().WithContext(ctx).Save(&profile).Error; err != nil {
		return Status{}, err
	}
	return statusFromProfile(profile, false), nil
}

// Apply 仅在服务端开放注册时申请账户，首个申请账户由服务端原子提升为管理员。
func (s *Service) Apply(ctx context.Context, serverURL string, displayName string) (RegistrationResult, error) {
	baseURL, err := normaliseServerURL(serverURL)
	if err != nil {
		return RegistrationResult{}, err
	}
	config, err := s.GetPublicConfig(ctx, baseURL)
	if err != nil {
		return RegistrationResult{}, err
	}
	if !config.RegistrationEnabled {
		return RegistrationResult{}, errors.New("registration is disabled")
	}
	var registered registrationResponse
	input := map[string]string{"displayName": strings.TrimSpace(displayName)}
	if err := s.doJSON(ctx, http.MethodPost, baseURL+"/v1/auth/register", "", input, &registered); err != nil {
		return RegistrationResult{}, err
	}
	profile := profileForAccount(baseURL, registered.UserKey, registered.Account, config)
	if err := s.db().WithContext(ctx).Save(&profile).Error; err != nil {
		return RegistrationResult{}, err
	}
	return RegistrationResult{Status: statusFromProfile(profile, false), UserKey: registered.UserKey}, nil
}

// Configure 更新周期同步开关和分钟间隔，并遵守管理员在服务端设置的动态上下限。
func (s *Service) Configure(ctx context.Context, autoSync bool, intervalMinutes int) (Status, error) {
	profile, err := s.loadProfile(ctx)
	if err != nil {
		return Status{}, err
	}
	if intervalMinutes < profile.MinSyncIntervalMinutes || intervalMinutes > profile.MaxSyncIntervalMinutes {
		return Status{}, errors.New("sync interval is outside the server allowed range")
	}
	if err := s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).
		Updates(map[string]any{"auto_sync": autoSync, "interval_minutes": intervalMinutes}).Error; err != nil {
		return Status{}, err
	}
	return s.GetStatus(ctx)
}

// Logout 只断开当前设备；永久密钥仍可继续用于其他设备，撤销必须由管理员执行。
func (s *Service) Logout(ctx context.Context) error {
	return s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).
		Updates(map[string]any{
			"account_id": "", "server_url": "", "display_name": "", "user_key": "", "is_admin": false,
			"registration_enabled": false, "revision": 0, "last_attempt_at": 0, "last_success_at": 0, "last_error": "",
		}).Error
}

// SyncNow 执行一次同步；uploadLocal=true 会扫描并上传当前完整本地书架，否则只处理上次成功后的变更。
func (s *Service) SyncNow(ctx context.Context, uploadLocal bool) (SyncResult, error) {
	return s.syncNow(ctx, uploadLocal)
}

// ListCatalog 由桌面客户端直接读取网站当前页，并在已连接时合并同步服务中用户公开上传的书籍。
func (s *Service) ListCatalog(ctx context.Context, query string, category string, page int) ([]CatalogBook, error) {
	profile, err := s.loadProfile(ctx)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	category = strings.TrimSpace(category)
	if page < 1 {
		page = 1
	}
	websiteBooks, websiteErr := s.listWebsiteCatalog(ctx, query, category, page)
	serverBooks := make([]CatalogBook, 0)
	if profile.UserKey != "" && page == 1 {
		values := url.Values{}
		values.Set("query", query)
		values.Set("category", category)
		serverErr := s.doJSON(ctx, http.MethodGet, profile.ServerURL+"/v1/catalog/books?"+values.Encode(), profile.UserKey, nil, &serverBooks)
		if serverErr != nil {
			s.logger.Warn("load server catalog", "error", serverErr)
		}
	}
	if websiteErr != nil && len(serverBooks) == 0 {
		return nil, websiteErr
	}
	var localRows []storage.LibraryBook
	if err := s.db().WithContext(ctx).Select("book_key").Where("deleted = false AND book_key <> ''").Find(&localRows).Error; err != nil {
		return nil, err
	}
	inLibrary := make(map[string]struct{}, len(localRows))
	for _, row := range localRows {
		inLibrary[row.BookKey] = struct{}{}
	}
	// 服务端记录在第一页优先展示；网页记录按 bookKey 去重，并由本地数据库修正加入状态。
	items := make([]CatalogBook, 0, len(serverBooks)+len(websiteBooks))
	seen := make(map[string]struct{}, len(serverBooks)+len(websiteBooks))
	for _, book := range append(serverBooks, websiteBooks...) {
		if _, exists := seen[book.BookKey]; exists {
			continue
		}
		seen[book.BookKey] = struct{}{}
		_, book.InLibrary = inLibrary[book.BookKey]
		items = append(items, book)
	}
	return items, nil
}

// ListCatalogCategories 返回网站稳定分类协议；浏览书集不应依赖用户是否配置了同步服务。
func (s *Service) ListCatalogCategories(ctx context.Context) ([]string, error) {
	return []string{"玄幻", "奇幻", "武侠", "仙侠", "都市", "历史", "军事", "游戏", "科幻", "灵异", "竞技", "二次元", "其他"}, nil
}

// AddCatalogBook 在服务端加入公开书籍后立即拉取增量，使本机书架无需等待下个周期同步。
func (s *Service) AddCatalogBook(ctx context.Context, ownerID string, bookKey string) (SyncResult, error) {
	profile, err := s.loadProfile(ctx)
	if err != nil {
		return SyncResult{}, err
	}
	if profile.UserKey == "" {
		return SyncResult{}, errors.New("sync account is not connected")
	}
	endpoint := profile.ServerURL + "/v1/catalog/books/" + url.PathEscape(ownerID) + "/" + url.PathEscape(bookKey) + "/add"
	if err := s.doJSON(ctx, http.MethodPost, endpoint, profile.UserKey, nil, nil); err != nil {
		return SyncResult{}, err
	}
	return s.syncNow(ctx, false)
}

func (s *Service) verifyAccount(ctx context.Context, baseURL string, userKey string) (accountResponse, PublicServerConfig, error) {
	var account accountResponse
	if err := s.doJSON(ctx, http.MethodGet, baseURL+"/v1/me", userKey, nil, &account); err != nil {
		return accountResponse{}, PublicServerConfig{}, err
	}
	config, err := s.GetPublicConfig(ctx, baseURL)
	return account, config, err
}

func profileForAccount(baseURL string, userKey string, account accountResponse, config PublicServerConfig) storage.SyncProfile {
	interval := clampInterval(defaultIntervalMinutes, config)
	return storage.SyncProfile{
		ID: 1, AccountID: account.ID, ServerURL: baseURL, DisplayName: account.DisplayName,
		UserKey: userKey, IsAdmin: account.IsAdmin, RegistrationEnabled: config.RegistrationEnabled,
		MaxUploadMB: config.MaxUploadMB, MinSyncIntervalMinutes: config.MinSyncIntervalMinutes,
		MaxSyncIntervalMinutes: config.MaxSyncIntervalMinutes, Revision: 0,
		AutoSync: true, IntervalMinutes: interval,
	}
}

func clampInterval(interval int, config PublicServerConfig) int {
	if interval < config.MinSyncIntervalMinutes {
		return config.MinSyncIntervalMinutes
	}
	if interval > config.MaxSyncIntervalMinutes {
		return config.MaxSyncIntervalMinutes
	}
	return interval
}

func (s *Service) refreshProfileConfig(ctx context.Context, profile storage.SyncProfile) (storage.SyncProfile, error) {
	config, err := s.GetPublicConfig(ctx, profile.ServerURL)
	if err != nil {
		return storage.SyncProfile{}, err
	}
	profile.RegistrationEnabled = config.RegistrationEnabled
	profile.MaxUploadMB = config.MaxUploadMB
	profile.MinSyncIntervalMinutes = config.MinSyncIntervalMinutes
	profile.MaxSyncIntervalMinutes = config.MaxSyncIntervalMinutes
	profile.IntervalMinutes = clampInterval(profile.IntervalMinutes, config)
	// 每次同步刷新动态约束，使使用同一密钥的所有设备最终采用管理员的新配置。
	if err := s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).Updates(map[string]any{
		"registration_enabled": profile.RegistrationEnabled, "max_upload_mb": profile.MaxUploadMB,
		"min_sync_interval_minutes": profile.MinSyncIntervalMinutes, "max_sync_interval_minutes": profile.MaxSyncIntervalMinutes,
		"interval_minutes": profile.IntervalMinutes,
	}).Error; err != nil {
		return storage.SyncProfile{}, err
	}
	return profile, nil
}

func (s *Service) loadProfile(ctx context.Context) (storage.SyncProfile, error) {
	var profile storage.SyncProfile
	if err := s.db().WithContext(ctx).First(&profile, "id = ?", 1).Error; err != nil {
		return storage.SyncProfile{}, err
	}
	return profile, nil
}

func (s *Service) runScheduledSync() {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Minute)
	defer cancel()
	profile, err := s.loadProfile(ctx)
	if err != nil || !profile.AutoSync || profile.UserKey == "" {
		return
	}
	interval := time.Duration(profile.IntervalMinutes) * time.Minute
	if profile.LastAttemptAt > 0 && time.Since(time.UnixMilli(profile.LastAttemptAt)) < interval {
		return
	}
	if _, err := s.syncNow(ctx, false); err != nil {
		s.logger.Warn("scheduled novel sync failed", "error", err)
	}
}

func statusFromProfile(profile storage.SyncProfile, syncing bool) Status {
	return Status{
		Connected: profile.UserKey != "", ServerURL: profile.ServerURL, DisplayName: profile.DisplayName,
		IsAdmin: profile.IsAdmin, RegistrationEnabled: profile.RegistrationEnabled, MaxUploadMB: profile.MaxUploadMB,
		MinSyncIntervalMinutes: profile.MinSyncIntervalMinutes, MaxSyncIntervalMinutes: profile.MaxSyncIntervalMinutes,
		Revision: profile.Revision, AutoSync: profile.AutoSync, IntervalMinutes: profile.IntervalMinutes,
		LastAttemptAt: profile.LastAttemptAt, LastSuccessAt: profile.LastSuccessAt,
		LastError: profile.LastError, Syncing: syncing,
	}
}

func normaliseServerURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("server URL must use http or https")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("server URL must not contain credentials, query or fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return strings.TrimRight(parsed.String(), "/"), nil
}
