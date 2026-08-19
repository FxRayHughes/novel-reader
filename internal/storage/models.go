package storage

import "gorm.io/gorm"

// ModelDescriptor 是模型在持久化层的"元数据"包装：
// 除了 GORM struct 本身，还附带表名 / i18n 标签 key / 是否允许"手动清空"。
//
// 这样数据存储设置页可以列出每张表的占用情况、并对"非敏感、可重建"的表
// 提供一键清空。新增表时遵循同样规范，i18n 键名由开发者填，UI 自动展示。
type ModelDescriptor struct {
	// Model 是 GORM 模型实例的指针（&Preference{}）。
	Model any
	// TableName SQLite 中的实际表名。
	// 必须显式提供：业务方可能用 GORM TableName() 钩子重命名，避免推断不一致。
	TableName string
	// LabelKey 设置页展示的 i18n 路径，文案在
	// settings.database.tables.<key>.{label,description}。
	LabelKey string
	// Clearable=true 表示允许在设置页手动清空。
	// 涉及"用户输入" / "敏感凭据" / "无法重建的关键状态"的表设为 false。
	// 当前业务表的判断：
	//   - preferences   = true：UI 行为开关，重置即默认
	//   - app_settings  = false：主题选择 / 自定义主题 / 语言，"全清"会重置用户视觉设置，应让用户走具体的"重置"动作
	//   - library_books = false：书架是用户主动整理的数据，只能从书架界面逐本移除
	//   - sync_profiles = false：包含永久用户密钥和服务地址，只能通过同步账户界面断开或更换账户
	Clearable bool
}

// AllModels 是 AutoMigrate 与设置页的注册中心。
// 加新表只需要：
//  1. 在 storage 包内新建 *.go 文件定义 GORM 结构体
//  2. 把对应 ModelDescriptor 追加到这里
//  3. 重启应用 → 自动建表
//
// AutoMigrate 会自动做：建表、加列、加索引、加外键、改列类型。
// 不会做：删列、删表、重命名（保留旧 schema 不丢数据，但不会清理）。
//
// 重命名字段需手写一次性数据迁移钩子；这种情况极少见。
var AllModels = []ModelDescriptor{
	{
		Model:     &Preference{},
		TableName: "preferences",
		LabelKey:  "preferences",
		Clearable: true,
	},
	{
		Model:     &AppSettings{},
		TableName: "app_settings",
		LabelKey:  "appSettings",
		Clearable: false,
	},
	{
		Model:     &LibraryBook{},
		TableName: "library_books",
		LabelKey:  "libraryBooks",
		Clearable: false,
	},
	{
		Model:     &SyncProfile{},
		TableName: "sync_profiles",
		LabelKey:  "syncProfiles",
		Clearable: false,
	},
	{
		Model:     &ReaderBookmark{},
		TableName: "reader_bookmarks",
		LabelKey:  "readerBookmarks",
		Clearable: false,
	},
}

// Preference 行式偏好存储：每个键一行，便于增量加新键不改 schema。
// Value 用 TEXT 存 JSON，让前端可以直接放任意可序列化值。
type Preference struct {
	Key       string `gorm:"primaryKey;size:128"`
	Value     string `gorm:"type:text;not null"`
	UpdatedAt int64  `gorm:"autoUpdateTime:milli"`
}

// AppSettings 是单行表（CHECK id=1 锁死）：
// 保存"必有且唯一"的应用级配置。和 Preference 的区别：
//   - 这里的字段是已知有限集，schema 强校验
//   - Preference 是开放键值，业务方可以随时塞新键
type AppSettings struct {
	ID           uint   `gorm:"primaryKey;check:id = 1"`
	ThemeChoice  string `gorm:"size:64;not null;default:'system'"`
	CustomTheme  string `gorm:"type:text"`                       // JSON: { mode, palette }
	LocaleChoice string `gorm:"size:32;not null;default:'auto'"` // 'auto' | LocaleCode
	UpdatedAt    int64  `gorm:"autoUpdateTime:milli"`
}

// LibraryBook 保存书架索引；用户原文件只记录路径，服务端下载的副本由 Managed 标识。
// Private 属于跨设备书籍元数据，反向存储让数据库零值天然表示“默认公开”，也能可靠保存明确的私有选择。
// 删除采用墓碑而非硬删除，必须保留 BookKey 才能把动作传播到其他设备。
type LibraryBook struct {
	Path         string `gorm:"primaryKey;type:text"`
	BookKey      string `gorm:"index;size:128"`
	ContentHash  string `gorm:"size:128"`
	Title        string `gorm:"size:256;not null"`
	Author       string `gorm:"size:128"`
	Category     string `gorm:"index;size:80"`
	Size         int64  `gorm:"not null"`
	AddedAt      int64  `gorm:"autoCreateTime:milli;index;not null"`
	LastOpenedAt int64  `gorm:"index;not null;default:0"`
	Deleted      bool   `gorm:"index;not null;default:false"`
	Managed      bool   `gorm:"not null;default:false"`
	Private      bool   `gorm:"index;not null;default:false"`
	UpdatedAt    int64  `gorm:"autoUpdateTime:milli;not null"`
}

// SyncProfile 是固定槽位 ID=1 的同步账户、永久用户密钥与增量游标。
// UserKey 仅供 Go HTTP 客户端使用，Wails 对外状态绝不能暴露；同一密钥可供多个设备共享同一账户时间线。
type SyncProfile struct {
	ID                     uint   `gorm:"primaryKey;check:id = 1"`
	AccountID              string `gorm:"size:32"`
	ServerURL              string `gorm:"size:2048"`
	DisplayName            string `gorm:"size:80"`
	UserKey                string `gorm:"type:text"`
	IsAdmin                bool   `gorm:"not null;default:false"`
	RegistrationEnabled    bool   `gorm:"not null;default:false"`
	MaxUploadMB            int    `gorm:"not null;default:128"`
	MinSyncIntervalMinutes int    `gorm:"not null;default:5"`
	MaxSyncIntervalMinutes int    `gorm:"not null;default:1440"`
	Revision               int64  `gorm:"not null;default:0"`
	AutoSync               bool   `gorm:"not null;default:true"`
	IntervalMinutes        int    `gorm:"not null;default:15"`
	LastAttemptAt          int64  `gorm:"not null;default:0"`
	LastSuccessAt          int64  `gorm:"not null;default:0"`
	LastError              string `gorm:"type:text"`
	UpdatedAt              int64  `gorm:"autoUpdateTime:milli;not null"`
}

// ReaderBookmark 是可离线创建并跨设备同步的书签记录。
// AccountID 防止用户切换同步账户后把上一账户的书签上传给新账户，Deleted 用于传播删除。
type ReaderBookmark struct {
	AccountID    string  `gorm:"primaryKey;size:32"`
	ID           string  `gorm:"primaryKey;size:64"`
	BookKey      string  `gorm:"index;size:128;not null"`
	ChapterIndex int     `gorm:"not null"`
	ScrollRatio  float64 `gorm:"not null"`
	Title        string  `gorm:"size:256"`
	Note         string  `gorm:"size:2000"`
	Deleted      bool    `gorm:"not null;default:false"`
	CreatedAt    int64   `gorm:"not null"`
	UpdatedAt    int64   `gorm:"index;not null"`
}

// modelObjs 把 ModelDescriptor 列表展开成 AutoMigrate 需要的 any 切片。
func modelObjs() []any {
	out := make([]any, 0, len(AllModels))
	for _, m := range AllModels {
		out = append(out, m.Model)
	}
	return out
}

// autoMigrate 把所有 model 同步到当前数据库。
func autoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(modelObjs()...)
}

// FindDescriptor 按表名查找 ModelDescriptor；找不到返回 nil。
// storagesvc.ClearTable 用它做白名单校验，避免任意 SQL 注入。
func FindDescriptor(tableName string) *ModelDescriptor {
	for i := range AllModels {
		if AllModels[i].TableName == tableName {
			return &AllModels[i]
		}
	}
	return nil
}

// ensureSingletonSettings 保证 app_settings 至少存在一行，让上层
// 可以直接 First / Save 而不需要 First or Create 两段逻辑。
func ensureSingletonSettings(db *gorm.DB) error {
	if err := db.FirstOrCreate(&AppSettings{ID: 1}, AppSettings{
		ID:           1,
		ThemeChoice:  "system",
		LocaleChoice: "auto",
	}).Error; err != nil {
		return err
	}
	return db.FirstOrCreate(&SyncProfile{ID: 1}, SyncProfile{
		ID: 1, AutoSync: true, IntervalMinutes: 15,
	}).Error
}

// clearLegacySyncCredentials 清除旧邮箱密码会话客户端遗留的字段值。
// AutoMigrate 不删除列，因此必须主动擦除已经失效的 bearer token，避免无用凭据长期留在用户磁盘。
func clearLegacySyncCredentials(db *gorm.DB) error {
	legacyColumns := map[string]any{
		"email":            "",
		"token":            "",
		"token_expires_at": int64(0),
	}
	for column, value := range legacyColumns {
		if !db.Migrator().HasColumn("sync_profiles", column) {
			continue
		}
		if err := db.Table("sync_profiles").Where("id = ?", 1).UpdateColumn(column, value).Error; err != nil {
			return err
		}
	}
	return nil
}
