package syncserver

// 表名属于持久化协议：显式固定后，重命名 Go 类型不会意外创建新表或使旧部署数据失联。
const (
	userTableName      = "user_models"
	accessKeyTableName = "access_key_models"
)

// userModel 保存密钥账户、管理员标记与同步游标。
// LegacyEmail/LegacyPasswordHash 只为兼容早期 PostgreSQL 非空列，新鉴权流程绝不读取它们。
type userModel struct {
	ID                 string `gorm:"primaryKey;size:32"`
	LegacyEmail        string `gorm:"column:email;uniqueIndex;size:320;not null"`
	DisplayName        string `gorm:"size:80;not null"`
	LegacyPasswordHash string `gorm:"column:password_hash;size:96;not null;default:''"`
	IsAdmin            bool   `gorm:"index;not null;default:false"`
	Disabled           bool   `gorm:"index;not null;default:false"`
	SyncRevision       int64  `gorm:"not null;default:0"`
	CreatedAt          int64  `gorm:"autoCreateTime:milli;not null"`
	UpdatedAt          int64  `gorm:"autoUpdateTime:milli;not null"`
}

func (userModel) TableName() string { return userTableName }

// accessKeyModel 只保存永久用户密钥的 SHA-256。
// 同一密钥可安全用于多个设备，它们通过共同 UserID 进入同一 revision 时间线。
type accessKeyModel struct {
	ID         string `gorm:"primaryKey;size:32"`
	UserID     string `gorm:"index;size:32;not null"`
	KeyHash    string `gorm:"uniqueIndex;size:64;not null"`
	Label      string `gorm:"size:80;not null"`
	Disabled   bool   `gorm:"index;not null;default:false"`
	LastUsedAt int64  `gorm:"index;not null;default:0"`
	CreatedAt  int64  `gorm:"autoCreateTime:milli;not null"`
	UpdatedAt  int64  `gorm:"autoUpdateTime:milli;not null"`
}

func (accessKeyModel) TableName() string { return accessKeyTableName }

// serverConfigModel 是管理员可在线调整的固定槽位配置。
// 数据库、监听地址、存储路径和 CORS 仍属于启动配置，运行时修改会破坏连接或文件一致性。
type serverConfigModel struct {
	ID                     uint  `gorm:"primaryKey;check:id = 1"`
	RegistrationEnabled    bool  `gorm:"not null;default:true"`
	MaxUploadMB            int   `gorm:"not null;default:128"`
	MinSyncIntervalMinutes int   `gorm:"not null;default:5"`
	MaxSyncIntervalMinutes int   `gorm:"not null;default:1440"`
	UpdatedAt              int64 `gorm:"autoUpdateTime:milli;not null"`
}

// libraryItemModel 使用 UserID+BookKey 作为复合主键。
// Private 反向存储可见性，让数据库零值和旧数据迁移都天然表示“默认公开”。
// Deleted 保留墓碑，旧设备下一次增量同步时才能知道该书已被移出书架。
type libraryItemModel struct {
	UserID       string `gorm:"primaryKey;size:32"`
	BookKey      string `gorm:"primaryKey;size:128"`
	Title        string `gorm:"size:256;not null"`
	Author       string `gorm:"size:128"`
	Category     string `gorm:"index;size:80"`
	FileName     string `gorm:"size:512"`
	FileSize     int64  `gorm:"not null;default:0"`
	ContentHash  string `gorm:"size:128"`
	StorageKey   string `gorm:"size:256"`
	Encoding     string `gorm:"size:32"`
	ChapterCount int    `gorm:"not null;default:0"`
	Private      bool   `gorm:"index;not null;default:false"`
	Deleted      bool   `gorm:"not null;default:false"`
	Revision     int64  `gorm:"index;not null"`
	UpdatedAt    int64  `gorm:"not null"`
}

// bookChapterModel 保存上传时已经完成解码和识别的章节。
// 复合主键保证章节仅属于指定账户和书籍，正文读取不再触碰或重新解析原始 TXT。
type bookChapterModel struct {
	UserID       string  `gorm:"primaryKey;size:32"`
	BookKey      string  `gorm:"primaryKey;size:128"`
	ChapterIndex int     `gorm:"primaryKey"`
	Title        string  `gorm:"size:256;not null"`
	Volume       *string `gorm:"size:256"`
	Body         string  `gorm:"type:text;not null"`
	BodyLength   int     `gorm:"not null"`
}

// progressModel 每个用户每本书只有一个最新阅读位置。
type progressModel struct {
	UserID       string  `gorm:"primaryKey;size:32"`
	BookKey      string  `gorm:"primaryKey;size:128"`
	ChapterIndex int     `gorm:"not null"`
	ScrollRatio  float64 `gorm:"not null"`
	ChapterTitle string  `gorm:"size:256"`
	Deleted      bool    `gorm:"not null;default:false"`
	Revision     int64   `gorm:"index;not null"`
	UpdatedAt    int64   `gorm:"not null"`
}

// bookmarkModel 的 ID 由任一客户端生成或由服务端补齐，便于离线创建后再同步。
type bookmarkModel struct {
	UserID       string  `gorm:"primaryKey;size:32"`
	ID           string  `gorm:"primaryKey;size:64"`
	BookKey      string  `gorm:"index;size:128;not null"`
	ChapterIndex int     `gorm:"not null"`
	ScrollRatio  float64 `gorm:"not null"`
	Title        string  `gorm:"size:256"`
	Note         string  `gorm:"size:2000"`
	Deleted      bool    `gorm:"not null;default:false"`
	Revision     int64   `gorm:"index;not null"`
	CreatedAt    int64   `gorm:"not null"`
	UpdatedAt    int64   `gorm:"not null"`
}

// settingModel 保存允许跨设备共享的用户配置。
// Value 始终是 JSON 字符串，服务端不解释具体 UI 结构，只负责账户隔离、修订号和删除墓碑。
type settingModel struct {
	UserID    string `gorm:"primaryKey;size:32"`
	Key       string `gorm:"primaryKey;size:128"`
	Value     string `gorm:"type:text;not null"`
	Deleted   bool   `gorm:"not null;default:false"`
	Revision  int64  `gorm:"index;not null"`
	UpdatedAt int64  `gorm:"not null"`
}

// Account 是认证接口可公开返回的账户信息。
type Account struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	Revision    int64  `json:"revision"`
}

// PublicServerConfig 可匿名读取，客户端据此决定是否展示申请入口和允许的同步区间。
type PublicServerConfig struct {
	RegistrationEnabled    bool `json:"registrationEnabled"`
	MaxUploadMB            int  `json:"maxUploadMB"`
	MinSyncIntervalMinutes int  `json:"minSyncIntervalMinutes"`
	MaxSyncIntervalMinutes int  `json:"maxSyncIntervalMinutes"`
}

// AdminUser 是管理员用户列表中的脱敏账户视图。
type AdminUser struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"displayName"`
	IsAdmin     bool       `json:"isAdmin"`
	Disabled    bool       `json:"disabled"`
	CreatedAt   int64      `json:"createdAt"`
	Keys        []AdminKey `json:"keys"`
}

// AdminKey 只公开密钥元数据；明文仅在创建或轮换响应中出现一次。
type AdminKey struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Disabled   bool   `json:"disabled"`
	LastUsedAt int64  `json:"lastUsedAt"`
	CreatedAt  int64  `json:"createdAt"`
}

// IssuedKey 是管理员创建用户或密钥时的一次性凭据响应。
type IssuedKey struct {
	UserID  string `json:"userId"`
	KeyID   string `json:"keyId"`
	UserKey string `json:"userKey"`
}

// LibraryItem 是可同步的书架元数据；ContentAvailable 表示服务端已经保存对应 TXT 正文。
type LibraryItem struct {
	BookKey          string `json:"bookKey"`
	Title            string `json:"title"`
	Author           string `json:"author"`
	Category         string `json:"category"`
	FileName         string `json:"fileName"`
	FileSize         int64  `json:"fileSize"`
	ContentHash      string `json:"contentHash"`
	ContentAvailable bool   `json:"contentAvailable"`
	Encoding         string `json:"encoding"`
	ChapterCount     int    `json:"chapterCount"`
	// Public 使用指针区分旧客户端未发送字段与明确设为私有；缺省值按公开兼容。
	Public    *bool `json:"public,omitempty"`
	Deleted   bool  `json:"deleted"`
	Revision  int64 `json:"revision"`
	UpdatedAt int64 `json:"updatedAt"`
}

// CatalogBook 是跨用户书集的脱敏视图，不暴露存储路径、内容哈希或任何账户密钥。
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

// ChapterSummary 是目录接口返回的轻量章节信息，不携带正文以控制书架与目录请求体积。
type ChapterSummary struct {
	Index      int     `json:"index"`
	Title      string  `json:"title"`
	Volume     *string `json:"volume"`
	BodyLength int     `json:"bodyLength"`
}

// BookChapter 是单章阅读接口返回的已解码正文。
type BookChapter struct {
	Index      int     `json:"index"`
	Title      string  `json:"title"`
	Volume     *string `json:"volume"`
	Body       string  `json:"body"`
	BodyLength int     `json:"bodyLength"`
}

// Progress 是跨设备同步的章节与章内滚动位置。
type Progress struct {
	BookKey      string  `json:"bookKey"`
	ChapterIndex int     `json:"chapterIndex"`
	ScrollRatio  float64 `json:"scrollRatio"`
	ChapterTitle string  `json:"chapterTitle"`
	Deleted      bool    `json:"deleted"`
	Revision     int64   `json:"revision"`
	UpdatedAt    int64   `json:"updatedAt"`
}

// Bookmark 是用户在正文中的命名位置与笔记。
type Bookmark struct {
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

// Setting 是主题、语言、阅读排版等用户配置的增量同步记录。
type Setting struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Deleted   bool   `json:"deleted"`
	Revision  int64  `json:"revision"`
	UpdatedAt int64  `json:"updatedAt"`
}

// SyncPayload 是客户端批量上传书架、进度和书签的请求体。
type SyncPayload struct {
	Library   []LibraryItem `json:"library"`
	Progress  []Progress    `json:"progress"`
	Bookmarks []Bookmark    `json:"bookmarks"`
	Settings  []Setting     `json:"settings"`
}

// SyncSnapshot 是按服务端 revision 返回的增量结果。
type SyncSnapshot struct {
	Revision  int64         `json:"revision"`
	Library   []LibraryItem `json:"library"`
	Progress  []Progress    `json:"progress"`
	Bookmarks []Bookmark    `json:"bookmarks"`
	Settings  []Setting     `json:"settings"`
}
