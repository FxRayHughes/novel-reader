// Package syncclient 提供桌面端永久密钥连接、增量同步和后台定时调度。
package syncclient

// Status 是同步设置页可展示的脱敏账户状态，永远不包含永久用户密钥。
type Status struct {
	Connected              bool   `json:"connected"`
	ServerURL              string `json:"serverUrl"`
	DisplayName            string `json:"displayName"`
	IsAdmin                bool   `json:"isAdmin"`
	RegistrationEnabled    bool   `json:"registrationEnabled"`
	MaxUploadMB            int    `json:"maxUploadMB"`
	MinSyncIntervalMinutes int    `json:"minSyncIntervalMinutes"`
	MaxSyncIntervalMinutes int    `json:"maxSyncIntervalMinutes"`
	Revision               int64  `json:"revision"`
	AutoSync               bool   `json:"autoSync"`
	IntervalMinutes        int    `json:"intervalMinutes"`
	LastAttemptAt          int64  `json:"lastAttemptAt"`
	LastSuccessAt          int64  `json:"lastSuccessAt"`
	LastError              string `json:"lastError"`
	Syncing                bool   `json:"syncing"`
}

// PublicServerConfig 是匿名可读的服务能力，客户端据此决定是否展示密钥申请入口。
type PublicServerConfig struct {
	RegistrationEnabled    bool `json:"registrationEnabled"`
	MaxUploadMB            int  `json:"maxUploadMB"`
	MinSyncIntervalMinutes int  `json:"minSyncIntervalMinutes"`
	MaxSyncIntervalMinutes int  `json:"maxSyncIntervalMinutes"`
}

// RegistrationResult 同时返回已连接状态和只显示一次的明文密钥。
type RegistrationResult struct {
	Status  Status `json:"status"`
	UserKey string `json:"userKey"`
}

// AdminState 聚合管理界面一次渲染所需的配置与用户密钥元数据。
type AdminState struct {
	Config PublicServerConfig `json:"config"`
	Users  []AdminUser        `json:"users"`
}

// AdminUser 是管理员可编辑的账户视图；多个密钥仍映射到同一用户与同步 revision。
type AdminUser struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"displayName"`
	IsAdmin     bool       `json:"isAdmin"`
	Disabled    bool       `json:"disabled"`
	CreatedAt   int64      `json:"createdAt"`
	Keys        []AdminKey `json:"keys"`
}

// AdminKey 只包含密钥元数据，服务端不可能恢复已经签发过的明文。
type AdminKey struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Disabled   bool   `json:"disabled"`
	LastUsedAt int64  `json:"lastUsedAt"`
	CreatedAt  int64  `json:"createdAt"`
}

// IssuedKey 是管理员创建用户或新增设备密钥时的一次性明文响应。
type IssuedKey struct {
	UserID  string `json:"userId"`
	KeyID   string `json:"keyId"`
	UserKey string `json:"userKey"`
}

// SyncResult 汇总一次同步实际处理的记录数量，便于用户确认手动操作结果。
type SyncResult struct {
	Revision        int64 `json:"revision"`
	UploadedBooks   int   `json:"uploadedBooks"`
	DownloadedBooks int   `json:"downloadedBooks"`
	PushedRecords   int   `json:"pushedRecords"`
	PulledRecords   int   `json:"pulledRecords"`
	CompletedAt     int64 `json:"completedAt"`
}

type accountResponse struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	Revision    int64  `json:"revision"`
}

type registrationResponse struct {
	Account accountResponse `json:"account"`
	UserKey string          `json:"userKey"`
}

type libraryItem struct {
	BookKey          string `json:"bookKey"`
	Title            string `json:"title"`
	Author           string `json:"author"`
	Category         string `json:"category"`
	FileName         string `json:"fileName"`
	FileSize         int64  `json:"fileSize"`
	ContentHash      string `json:"contentHash"`
	ContentAvailable bool   `json:"contentAvailable"`
	// Public 使用指针保留“旧服务端未返回字段”的兼容语义，nil 时客户端按公开处理。
	Public    *bool `json:"public,omitempty"`
	Deleted   bool  `json:"deleted"`
	Revision  int64 `json:"revision"`
	UpdatedAt int64 `json:"updatedAt"`
}

// CatalogBook 是 Wails 前端可安全展示的公开书籍摘要。
type CatalogBook struct {
	OwnerID          string `json:"ownerId"`
	OwnerDisplayName string `json:"ownerDisplayName"`
	BookKey          string `json:"bookKey"`
	Title            string `json:"title"`
	Author           string `json:"author"`
	Category         string `json:"category"`
	FileSize         int64  `json:"fileSize"`
	Encoding         string `json:"encoding"`
	ChapterCount     int    `json:"chapterCount"`
	UploadedAt       int64  `json:"uploadedAt"`
	InLibrary        bool   `json:"inLibrary"`
	OwnedByMe        bool   `json:"ownedByMe"`
}

type progressItem struct {
	BookKey      string  `json:"bookKey"`
	ChapterIndex int     `json:"chapterIndex"`
	ScrollRatio  float64 `json:"scrollRatio"`
	ChapterTitle string  `json:"chapterTitle"`
	Deleted      bool    `json:"deleted"`
	Revision     int64   `json:"revision"`
	UpdatedAt    int64   `json:"updatedAt"`
}

type bookmarkItem struct {
	ID           string  `json:"id"`
	BookKey      string  `json:"bookKey"`
	ChapterIndex int     `json:"chapterIndex"`
	ScrollRatio  float64 `json:"scrollRatio"`
	Title        string  `json:"title"`
	Note         string  `json:"note"`
	Deleted      bool    `json:"deleted"`
	Revision     int64   `json:"revision"`
	CreatedAt    int64   `json:"createdAt"`
	UpdatedAt    int64   `json:"updatedAt"`
}

type settingItem struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Deleted   bool   `json:"deleted"`
	Revision  int64  `json:"revision"`
	UpdatedAt int64  `json:"updatedAt"`
}

type syncPayload struct {
	Library   []libraryItem  `json:"library"`
	Progress  []progressItem `json:"progress"`
	Bookmarks []bookmarkItem `json:"bookmarks"`
	Settings  []settingItem  `json:"settings"`
}

type syncSnapshot struct {
	Revision  int64          `json:"revision"`
	Library   []libraryItem  `json:"library"`
	Progress  []progressItem `json:"progress"`
	Bookmarks []bookmarkItem `json:"bookmarks"`
	Settings  []settingItem  `json:"settings"`
}

type readerProgress struct {
	ChapterIndex int     `json:"chapterIndex"`
	ScrollRatio  float64 `json:"scrollRatio"`
}
