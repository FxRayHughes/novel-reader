package syncclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"novelreader/internal/events"
	"novelreader/internal/storage"

	"gorm.io/gorm"
)

const progressPreferencePrefix = "reader.progress.v1:"

var syncablePreferenceKeys = []string{"showLogo", "showTooltip", "reader.settings.v1"}

func (s *Service) syncNow(ctx context.Context, uploadLocal bool) (result SyncResult, resultErr error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	s.syncing.Store(true)
	defer s.syncing.Store(false)

	profile, err := s.loadProfile(ctx)
	if err != nil {
		return SyncResult{}, err
	}
	if profile.UserKey == "" {
		return SyncResult{}, errors.New("sync account is not connected")
	}
	profile, err = s.refreshProfileConfig(ctx, profile)
	if err != nil {
		return SyncResult{}, err
	}
	attemptedAt := time.Now().UnixMilli()
	_ = s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).
		Updates(map[string]any{"last_attempt_at": attemptedAt, "last_error": ""}).Error
	defer func() {
		if resultErr != nil {
			_ = s.db().Model(&storage.SyncProfile{}).Where("id = ?", 1).
				Update("last_error", resultErr.Error()).Error
		}
	}()

	remoteInventory := make(map[string]libraryItem)
	if uploadLocal {
		fullSnapshot, err := s.pullSnapshot(ctx, profile, 0)
		if err != nil {
			return SyncResult{}, err
		}
		for _, item := range fullSnapshot.Library {
			remoteInventory[item.BookKey] = item
		}
	}

	uploaded, err := s.prepareAndUploadBooks(ctx, profile, uploadLocal, remoteInventory)
	if err != nil {
		return SyncResult{}, err
	}
	result.UploadedBooks = uploaded
	payload, err := s.buildPayload(ctx, profile, uploadLocal)
	if err != nil {
		return SyncResult{}, err
	}
	result.PushedRecords = payloadRecordCount(payload)
	if result.PushedRecords > 0 {
		var ignored syncSnapshot
		if err := s.doJSON(ctx, http.MethodPut, profile.ServerURL+"/v1/sync", profile.UserKey, payload, &ignored); err != nil {
			return SyncResult{}, err
		}
	}

	after := profile.Revision
	if uploadLocal {
		// 手动“上传本地并同步”以本地为先，随后拉取完整服务端快照补齐其他设备的书籍和配置。
		after = 0
	}
	snapshot, err := s.pullSnapshot(ctx, profile, after)
	if err != nil {
		return SyncResult{}, err
	}
	result.PulledRecords = snapshotRecordCount(snapshot)
	downloaded, err := s.applySnapshot(ctx, profile, snapshot)
	if err != nil {
		return SyncResult{}, err
	}
	result.DownloadedBooks = downloaded
	result.Revision = snapshot.Revision
	result.CompletedAt = time.Now().UnixMilli()
	if err := s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).
		Updates(map[string]any{
			"revision": snapshot.Revision, "last_success_at": result.CompletedAt,
			"last_attempt_at": attemptedAt, "last_error": "",
		}).Error; err != nil {
		return SyncResult{}, err
	}
	if s.app != nil {
		s.app.Event.Emit(events.SyncCompleted, result.CompletedAt)
	}
	return result, nil
}

func (s *Service) pullSnapshot(ctx context.Context, profile storage.SyncProfile, after int64) (syncSnapshot, error) {
	var snapshot syncSnapshot
	endpoint := fmt.Sprintf("%s/v1/sync?after=%d", profile.ServerURL, after)
	if err := s.doJSON(ctx, http.MethodGet, endpoint, profile.UserKey, nil, &snapshot); err != nil {
		return syncSnapshot{}, err
	}
	return snapshot, nil
}

func (s *Service) prepareAndUploadBooks(ctx context.Context, profile storage.SyncProfile, force bool, remote map[string]libraryItem) (int, error) {
	var books []storage.LibraryBook
	if err := s.db().WithContext(ctx).Find(&books).Error; err != nil {
		return 0, err
	}
	uploaded := 0
	for index := range books {
		book := &books[index]
		if book.Deleted {
			continue
		}
		if _, err := os.Stat(book.Path); err != nil {
			continue
		}
		needsIdentity := book.BookKey == "" || book.ContentHash == ""
		if force || needsIdentity {
			hash, size, err := hashFile(book.Path)
			if err != nil {
				return uploaded, err
			}
			book.BookKey = hash
			book.ContentHash = hash
			book.Size = size
			if err := s.db().WithContext(ctx).Model(&storage.LibraryBook{}).Where("path = ?", book.Path).
				Updates(map[string]any{"book_key": hash, "content_hash": hash, "size": size}).Error; err != nil {
				return uploaded, err
			}
		}
		remoteBook, exists := remote[book.BookKey]
		remoteMissingContent := !exists || remoteBook.Deleted || !remoteBook.ContentAvailable || remoteBook.ContentHash != book.ContentHash
		needsUpload := (needsIdentity && remoteMissingContent) || (force && remoteMissingContent)
		if !needsUpload {
			continue
		}
		if err := s.uploadBook(ctx, profile.UserKey, profile.ServerURL, book.BookKey, book.Title, book.Author, book.Path, !book.Private); err != nil {
			return uploaded, fmt.Errorf("upload %s: %w", book.Title, err)
		}
		uploaded++
		// 同一内容可能被多个本地路径引用；本轮内立即标记可用，避免重复上传和重复解析。
		remote[book.BookKey] = libraryItem{BookKey: book.BookKey, ContentHash: book.ContentHash, ContentAvailable: true}
	}
	return uploaded, nil
}

func (s *Service) buildPayload(ctx context.Context, profile storage.SyncProfile, force bool) (syncPayload, error) {
	payload := syncPayload{
		Library: []libraryItem{}, Progress: []progressItem{}, Bookmarks: []bookmarkItem{}, Settings: []settingItem{},
	}
	var books []storage.LibraryBook
	query := s.db().WithContext(ctx)
	if !force {
		query = query.Where("updated_at > ?", profile.LastSuccessAt)
	}
	if err := query.Find(&books).Error; err != nil {
		return syncPayload{}, err
	}
	for _, book := range books {
		if book.BookKey == "" {
			continue
		}
		payload.Library = append(payload.Library, libraryItem{
			BookKey: book.BookKey, Title: book.Title, Author: book.Author, Category: book.Category,
			FileName: filepath.Base(book.Path), FileSize: book.Size, ContentHash: book.ContentHash,
			Public: boolPointer(!book.Private), Deleted: book.Deleted, UpdatedAt: book.UpdatedAt,
		})
	}

	var progressRows []storage.Preference
	progressQuery := s.db().WithContext(ctx).Where("key LIKE ?", progressPreferencePrefix+"%")
	if !force {
		progressQuery = progressQuery.Where("updated_at > ?", profile.LastSuccessAt)
	}
	if err := progressQuery.Find(&progressRows).Error; err != nil {
		return syncPayload{}, err
	}
	for _, row := range progressRows {
		path := strings.TrimPrefix(row.Key, progressPreferencePrefix)
		var book storage.LibraryBook
		if err := s.db().WithContext(ctx).First(&book, "path = ? AND book_key <> ''", path).Error; err != nil {
			continue
		}
		var progress readerProgress
		if json.Unmarshal([]byte(row.Value), &progress) != nil {
			continue
		}
		payload.Progress = append(payload.Progress, progressItem{
			BookKey: book.BookKey, ChapterIndex: progress.ChapterIndex,
			ScrollRatio: progress.ScrollRatio, Deleted: book.Deleted, UpdatedAt: row.UpdatedAt,
		})
	}

	var bookmarks []storage.ReaderBookmark
	bookmarkQuery := s.db().WithContext(ctx).Where("account_id = ?", profile.AccountID)
	if !force {
		bookmarkQuery = bookmarkQuery.Where("updated_at > ?", profile.LastSuccessAt)
	}
	if err := bookmarkQuery.Find(&bookmarks).Error; err != nil {
		return syncPayload{}, err
	}
	for _, bookmark := range bookmarks {
		payload.Bookmarks = append(payload.Bookmarks, bookmarkItem{
			ID: bookmark.ID, BookKey: bookmark.BookKey, ChapterIndex: bookmark.ChapterIndex,
			ScrollRatio: bookmark.ScrollRatio, Title: bookmark.Title, Note: bookmark.Note,
			Deleted: bookmark.Deleted, CreatedAt: bookmark.CreatedAt, UpdatedAt: bookmark.UpdatedAt,
		})
	}

	settings, err := s.buildSettings(ctx, profile.LastSuccessAt, force)
	if err != nil {
		return syncPayload{}, err
	}
	payload.Settings = settings
	return payload, nil
}

func (s *Service) buildSettings(ctx context.Context, lastSuccessAt int64, force bool) ([]settingItem, error) {
	settings := make([]settingItem, 0, 6)
	var preferences []storage.Preference
	query := s.db().WithContext(ctx).Where("key IN ?", syncablePreferenceKeys)
	if !force {
		query = query.Where("updated_at > ?", lastSuccessAt)
	}
	if err := query.Find(&preferences).Error; err != nil {
		return nil, err
	}
	for _, preference := range preferences {
		if json.Valid([]byte(preference.Value)) {
			settings = append(settings, settingItem{Key: preference.Key, Value: preference.Value, UpdatedAt: preference.UpdatedAt})
		}
	}
	var appSettings storage.AppSettings
	if err := s.db().WithContext(ctx).First(&appSettings, "id = ?", 1).Error; err != nil {
		return nil, err
	}
	if force || appSettings.UpdatedAt > lastSuccessAt {
		theme, _ := json.Marshal(appSettings.ThemeChoice)
		locale, _ := json.Marshal(appSettings.LocaleChoice)
		custom := appSettings.CustomTheme
		if !json.Valid([]byte(custom)) {
			custom = "null"
		}
		settings = append(settings,
			settingItem{Key: "app.themeChoice.v1", Value: string(theme), UpdatedAt: appSettings.UpdatedAt},
			settingItem{Key: "app.customTheme.v1", Value: custom, UpdatedAt: appSettings.UpdatedAt},
			settingItem{Key: "app.localeChoice.v1", Value: string(locale), UpdatedAt: appSettings.UpdatedAt},
		)
	}
	return settings, nil
}

func (s *Service) applySnapshot(ctx context.Context, profile storage.SyncProfile, snapshot syncSnapshot) (int, error) {
	downloaded := 0
	for _, item := range snapshot.Library {
		count, err := s.applyLibraryItem(ctx, profile, item)
		if err != nil {
			return downloaded, err
		}
		downloaded += count
	}
	for _, progress := range snapshot.Progress {
		if err := s.applyProgress(ctx, progress); err != nil {
			return downloaded, err
		}
	}
	for _, bookmark := range snapshot.Bookmarks {
		// 本地脏判断只比较本机时钟，不能直接持久化可能存在偏差的服务端时间。
		localUpdatedAt := time.Now().UnixMilli()
		row := storage.ReaderBookmark{
			AccountID: profile.AccountID, ID: bookmark.ID, BookKey: bookmark.BookKey,
			ChapterIndex: bookmark.ChapterIndex, ScrollRatio: bookmark.ScrollRatio,
			Title: bookmark.Title, Note: bookmark.Note, Deleted: bookmark.Deleted,
			CreatedAt: bookmark.CreatedAt, UpdatedAt: localUpdatedAt,
		}
		if err := s.db().WithContext(ctx).Save(&row).Error; err != nil {
			return downloaded, err
		}
	}
	if err := s.applySettings(ctx, snapshot.Settings); err != nil {
		return downloaded, err
	}
	return downloaded, nil
}

func (s *Service) applyLibraryItem(ctx context.Context, profile storage.SyncProfile, item libraryItem) (int, error) {
	if item.Deleted {
		return 0, s.db().WithContext(ctx).Model(&storage.LibraryBook{}).Where("book_key = ?", item.BookKey).
			Updates(map[string]any{"deleted": true}).Error
	}
	public := true
	if item.Public != nil {
		public = *item.Public
	}
	var rows []storage.LibraryBook
	if err := s.db().WithContext(ctx).Where("book_key = ? AND deleted = false", item.BookKey).Find(&rows).Error; err != nil {
		return 0, err
	}
	for _, row := range rows {
		if row.ContentHash == item.ContentHash {
			if _, err := os.Stat(row.Path); err == nil {
				return 0, s.db().WithContext(ctx).Model(&storage.LibraryBook{}).Where("path = ?", row.Path).
					Updates(map[string]any{"title": item.Title, "author": item.Author, "category": item.Category, "size": item.FileSize, "private": !public}).Error
			}
		}
	}
	if !item.ContentAvailable {
		return 0, nil
	}
	managedPath := filepath.Join(filepath.Dir(s.holder.Current().Path), "synced-books", hashText(item.BookKey)+".txt")
	if err := s.downloadBook(ctx, profile.UserKey, profile.ServerURL, item.BookKey, managedPath); err != nil {
		return 0, fmt.Errorf("download %s: %w", item.Title, err)
	}
	// 远端内容胜出时隐藏失效或旧内容记录，但绝不覆盖用户原始文件。
	if err := s.db().WithContext(ctx).Model(&storage.LibraryBook{}).Where("book_key = ?", item.BookKey).
		Updates(map[string]any{"deleted": true}).Error; err != nil {
		return 0, err
	}
	now := time.Now().UnixMilli()
	row := storage.LibraryBook{
		Path: managedPath, BookKey: item.BookKey, ContentHash: item.ContentHash,
		Title: item.Title, Author: item.Author, Category: item.Category, Size: item.FileSize,
		AddedAt: now, Managed: true, Private: !public, Deleted: false, UpdatedAt: now,
	}
	if err := s.db().WithContext(ctx).Save(&row).Error; err != nil {
		return 0, err
	}
	return 1, nil
}

// boolPointer 让 JSON 能区分明确的 false 与兼容旧版本时的字段缺失。
func boolPointer(value bool) *bool { return &value }

func (s *Service) applyProgress(ctx context.Context, progress progressItem) error {
	var books []storage.LibraryBook
	if err := s.db().WithContext(ctx).Where("book_key = ? AND deleted = false", progress.BookKey).Find(&books).Error; err != nil {
		return err
	}
	for _, book := range books {
		key := progressPreferencePrefix + book.Path
		if progress.Deleted {
			if err := s.db().WithContext(ctx).Delete(&storage.Preference{}, "key = ?", key).Error; err != nil {
				return err
			}
			continue
		}
		value, _ := json.Marshal(readerProgress{ChapterIndex: progress.ChapterIndex, ScrollRatio: progress.ScrollRatio})
		if err := s.db().WithContext(ctx).Save(&storage.Preference{Key: key, Value: string(value)}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applySettings(ctx context.Context, settings []settingItem) error {
	return s.db().WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		for _, setting := range settings {
			switch setting.Key {
			case "showLogo", "showTooltip", "reader.settings.v1":
				if setting.Deleted {
					if err := transaction.Delete(&storage.Preference{}, "key = ?", setting.Key).Error; err != nil {
						return err
					}
				} else if err := transaction.Save(&storage.Preference{Key: setting.Key, Value: setting.Value}).Error; err != nil {
					return err
				}
			case "app.themeChoice.v1", "app.localeChoice.v1":
				var value string
				if setting.Deleted || json.Unmarshal([]byte(setting.Value), &value) != nil {
					continue
				}
				column := "theme_choice"
				if setting.Key == "app.localeChoice.v1" {
					column = "locale_choice"
				}
				if err := transaction.Model(&storage.AppSettings{}).Where("id = ?", 1).Update(column, value).Error; err != nil {
					return err
				}
			case "app.customTheme.v1":
				value := setting.Value
				if setting.Deleted || value == "null" {
					value = ""
				}
				if value != "" && !json.Valid([]byte(value)) {
					continue
				}
				if err := transaction.Model(&storage.AppSettings{}).Where("id = ?", 1).Update("custom_theme", value).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func hashFile(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	size, err := io.Copy(hasher, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func hashText(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func payloadRecordCount(payload syncPayload) int {
	return len(payload.Library) + len(payload.Progress) + len(payload.Bookmarks) + len(payload.Settings)
}

func snapshotRecordCount(snapshot syncSnapshot) int {
	return len(snapshot.Library) + len(snapshot.Progress) + len(snapshot.Bookmarks) + len(snapshot.Settings)
}
