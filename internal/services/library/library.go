// Package library 提供本地小说书架的持久化索引。
package library

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	booksvc "novelreader/internal/services/book"
	"novelreader/internal/storage"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// 文件名通常包含《书名》与“作者：姓名”；只提取明确标记，异常命名安全回退到完整文件名。
	titlePattern  = regexp.MustCompile(`^《([^》]+)》`)
	authorPattern = regexp.MustCompile(`作者[：:]\s*(.+)$`)
)

// Book 是前端书架卡片所需的稳定数据契约。
// Available 每次查询时根据文件系统计算，不写入数据库，避免文件移动后状态长期过期。
type Book struct {
	Path         string `json:"path"`
	BookKey      string `json:"bookKey"`
	Title        string `json:"title"`
	Author       string `json:"author"`
	Category     string `json:"category"`
	Size         int64  `json:"size"`
	AddedAt      int64  `json:"addedAt"`
	LastOpenedAt int64  `json:"lastOpenedAt"`
	Available    bool   `json:"available"`
	Public       bool   `json:"public"`
	// SyncStatus 由本地同步档案和书籍更新时间推导，前端不需要接触用户密钥。
	SyncStatus string `json:"syncStatus"`
}

// Service 通过可热切换的 Holder 访问当前 SQLite 数据库。
type Service struct {
	holder *storage.Holder
}

// New 创建书架服务；数据库位置切换后仍会自动使用新的活跃连接。
func New(holder *storage.Holder) *Service {
	return &Service{holder: holder}
}

func (s *Service) db() *gorm.DB {
	return s.holder.Current().GORM
}

// List 按最近阅读、最近添加的顺序返回书架。
func (s *Service) List(ctx context.Context) ([]Book, error) {
	var rows []storage.LibraryBook
	if err := s.db().WithContext(ctx).
		Where("deleted = false").
		Order("last_opened_at DESC").
		Order("added_at DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}

	var profile storage.SyncProfile
	// 同步档案是固定槽位；读取异常时安全退化为纯本地状态，不阻断书架展示。
	_ = s.db().WithContext(ctx).First(&profile, "id = ?", 1).Error
	books := make([]Book, 0, len(rows))
	for _, row := range rows {
		_, err := booksvc.Inspect(row.Path)
		books = append(books, toBook(row, err == nil, syncStatus(row, profile)))
	}
	return books, nil
}

// Add 把一批本地 TXT 加入书架；重复路径只刷新展示元数据，不重置添加与阅读时间。
func (s *Service) Add(ctx context.Context, paths []string) ([]Book, error) {
	if len(paths) == 0 {
		return []Book{}, nil
	}

	now := time.Now().UnixMilli()
	rows := make([]storage.LibraryBook, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		fileInfo, err := booksvc.Inspect(path)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[fileInfo.Path]; exists {
			continue
		}
		seen[fileInfo.Path] = struct{}{}
		title, author := parseDisplayMetadata(fileInfo.Name)
		rows = append(rows, storage.LibraryBook{
			Path:        fileInfo.Path,
			BookKey:     "",
			ContentHash: "",
			Title:       title,
			Author:      author,
			Size:        fileInfo.Size,
			AddedAt:     now,
			UpdatedAt:   now,
			Deleted:     false,
			Private:     false,
		})
	}

	if len(rows) > 0 {
		err := s.db().WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "path"}},
			// 重新导入可能意味着原文件内容已变化，清空哈希让下次同步重新计算稳定书籍 ID。
			DoUpdates: clause.AssignmentColumns([]string{"book_key", "content_hash", "title", "author", "size", "deleted", "updated_at"}),
		}).Create(&rows).Error
		if err != nil {
			return nil, err
		}
	}
	return s.List(ctx)
}

// SetVisibility 修改书籍在服务端书集中的可见性，并推进 UpdatedAt 让现有增量同步协议传播该变更。
func (s *Service) SetVisibility(ctx context.Context, path string, public bool) error {
	cleanPath := filepathClean(path)
	if cleanPath == "." {
		return errors.New("path required")
	}
	result := s.db().WithContext(ctx).Model(&storage.LibraryBook{}).
		Where("path = ? AND deleted = false", cleanPath).
		Updates(map[string]any{"private": !public, "updated_at": time.Now().UnixMilli()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("book was not found")
	}
	return nil
}

// MarkOpened 确保文件在书架中并更新最近阅读时间；阅读器成功解析后调用。
// 已存在记录不能再次走 Add，否则会清空跨设备 BookKey 并让每次打开都触发重新上传。
func (s *Service) MarkOpened(ctx context.Context, path string) error {
	cleanPath := filepathClean(path)
	var count int64
	if err := s.db().WithContext(ctx).Model(&storage.LibraryBook{}).
		Where("path = ? AND deleted = false", cleanPath).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		books, err := s.Add(ctx, []string{cleanPath})
		if err != nil {
			return err
		}
		if len(books) == 0 {
			return errors.New("book was not added")
		}
	}
	return s.db().WithContext(ctx).
		Model(&storage.LibraryBook{}).
		Where("path = ?", cleanPath).
		Update("last_opened_at", time.Now().UnixMilli()).Error
}

// Remove 将书架项标记为同步墓碑，不删除用户磁盘上的 TXT 文件。
// 保留 BookKey 才能让下一次增量同步把删除动作传播到其他设备。
func (s *Service) Remove(ctx context.Context, path string) error {
	cleanPath := filepathClean(path)
	if cleanPath == "." {
		return errors.New("path required")
	}
	return s.db().WithContext(ctx).Model(&storage.LibraryBook{}).
		Where("path = ?", cleanPath).
		Updates(map[string]any{"deleted": true, "updated_at": time.Now().UnixMilli()}).Error
}

func parseDisplayMetadata(name string) (string, string) {
	title := strings.TrimSpace(name)
	if match := titlePattern.FindStringSubmatch(name); len(match) > 1 {
		title = strings.TrimSpace(match[1])
	}
	author := ""
	if match := authorPattern.FindStringSubmatch(name); len(match) > 1 {
		author = strings.TrimSpace(match[1])
	}
	return title, author
}

func filepathClean(path string) string {
	return filepath.Clean(strings.TrimSpace(path))
}

// syncStatus 使用已成功同步时间作为提交边界：之后修改或尚无稳定 BookKey 的书都需要再次同步。
func syncStatus(row storage.LibraryBook, profile storage.SyncProfile) string {
	if profile.UserKey == "" {
		return "local"
	}
	needsSync := row.BookKey == "" || row.UpdatedAt > profile.LastSuccessAt
	if needsSync && profile.LastError != "" {
		return "error"
	}
	if needsSync {
		return "pending"
	}
	return "synced"
}

func toBook(row storage.LibraryBook, available bool, status string) Book {
	return Book{
		Path:         row.Path,
		BookKey:      row.BookKey,
		Title:        row.Title,
		Author:       row.Author,
		Category:     row.Category,
		Size:         row.Size,
		AddedAt:      row.AddedAt,
		LastOpenedAt: row.LastOpenedAt,
		Available:    available,
		Public:       !row.Private,
		SyncStatus:   status,
	}
}
