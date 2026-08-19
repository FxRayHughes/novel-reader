package syncserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const maxSyncRecords = 5_000

func (s *Server) handlePullSync(response http.ResponseWriter, request *http.Request) {
	after, err := parseRevision(request.URL.Query().Get("after"))
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalid_revision", "after must be a non-negative integer")
		return
	}
	account := accountFromContext(request.Context())
	snapshot, err := s.loadSnapshot(request.Context(), account.UserID, after)
	if err != nil {
		s.logger.Error("pull sync", "error", err, "userID", account.UserID)
		writeError(response, http.StatusInternalServerError, "sync_failed", "unable to load sync data")
		return
	}
	writeJSON(response, http.StatusOK, snapshot)
}

func (s *Server) handlePushSync(response http.ResponseWriter, request *http.Request) {
	var payload SyncPayload
	if err := decodeJSON(response, request, &payload); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	if len(payload.Library)+len(payload.Progress)+len(payload.Bookmarks)+len(payload.Settings) > maxSyncRecords {
		writeError(response, http.StatusRequestEntityTooLarge, "too_many_records", "a sync batch may contain at most 5000 records")
		return
	}
	if err := validateSyncPayload(payload); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_sync_data", err.Error())
		return
	}

	account := accountFromContext(request.Context())
	var before userModel
	if err := s.db.WithContext(request.Context()).Select("sync_revision").First(&before, "id = ?", account.UserID).Error; err != nil {
		writeError(response, http.StatusUnauthorized, "account_missing", "account no longer exists")
		return
	}
	filesToRemove := make([]string, 0)
	err := s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		for _, item := range payload.Library {
			var existing libraryItemModel
			err := transaction.First(&existing, "user_id = ? AND book_key = ?", account.UserID, item.BookKey).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			existingFound := err == nil
			revision, err := nextRevision(transaction, account.UserID)
			if err != nil {
				return err
			}
			storageKey := existing.StorageKey
			fileName := item.FileName
			fileSize := item.FileSize
			contentHash := item.ContentHash
			encoding := existing.Encoding
			chapterCount := existing.ChapterCount
			public := true
			if existingFound {
				// 旧客户端缺少 public 字段时保留已有选择；首次同步的旧记录才采用默认公开。
				public = !existing.Private
			}
			if item.Public != nil {
				public = *item.Public
			}
			if storageKey != "" {
				// 上传产生的文件属性和解析结果以服务端为准，普通元数据同步不能把它们清空。
				fileName = existing.FileName
				fileSize = existing.FileSize
				contentHash = existing.ContentHash
			}
			if item.Deleted {
				if storageKey != "" {
					filesToRemove = append(filesToRemove, storageKey)
				}
				storageKey = ""
				encoding = ""
				chapterCount = 0
				if err := transaction.Where("user_id = ? AND book_key = ?", account.UserID, item.BookKey).Delete(&bookChapterModel{}).Error; err != nil {
					return err
				}
			}
			row := libraryItemModel{
				UserID: account.UserID, BookKey: item.BookKey, Title: item.Title, Author: item.Author, Category: item.Category,
				FileName: fileName, FileSize: fileSize, ContentHash: contentHash, StorageKey: storageKey,
				Encoding: encoding, ChapterCount: chapterCount,
				Private: !public, Deleted: item.Deleted, Revision: revision, UpdatedAt: unixMilliNow(),
			}
			if err := transaction.Save(&row).Error; err != nil {
				return err
			}
		}
		for _, progress := range payload.Progress {
			revision, err := nextRevision(transaction, account.UserID)
			if err != nil {
				return err
			}
			row := progressModel{
				UserID: account.UserID, BookKey: progress.BookKey, ChapterIndex: progress.ChapterIndex,
				ScrollRatio: progress.ScrollRatio, ChapterTitle: progress.ChapterTitle,
				Deleted: progress.Deleted, Revision: revision, UpdatedAt: unixMilliNow(),
			}
			if err := transaction.Save(&row).Error; err != nil {
				return err
			}
		}
		for _, bookmark := range payload.Bookmarks {
			if bookmark.ID == "" {
				bookmark.ID = mustRandomValue(18)
			}
			revision, err := nextRevision(transaction, account.UserID)
			if err != nil {
				return err
			}
			createdAt := bookmark.CreatedAt
			if createdAt <= 0 {
				createdAt = unixMilliNow()
			}
			row := bookmarkModel{
				UserID: account.UserID, ID: bookmark.ID, BookKey: bookmark.BookKey,
				ChapterIndex: bookmark.ChapterIndex, ScrollRatio: bookmark.ScrollRatio,
				Title: bookmark.Title, Note: bookmark.Note, Deleted: bookmark.Deleted,
				Revision: revision, CreatedAt: createdAt, UpdatedAt: unixMilliNow(),
			}
			if err := transaction.Save(&row).Error; err != nil {
				return err
			}
		}
		for _, setting := range payload.Settings {
			revision, err := nextRevision(transaction, account.UserID)
			if err != nil {
				return err
			}
			row := settingModel{
				UserID: account.UserID, Key: setting.Key, Value: setting.Value,
				Deleted: setting.Deleted, Revision: revision, UpdatedAt: unixMilliNow(),
			}
			if err := transaction.Save(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.logger.Error("push sync", "error", err, "userID", account.UserID)
		writeError(response, http.StatusInternalServerError, "sync_failed", "unable to save sync data")
		return
	}
	for _, storageKey := range filesToRemove {
		s.removeStoredBookIfUnreferenced(request.Context(), storageKey)
	}

	snapshot, err := s.loadSnapshot(request.Context(), account.UserID, before.SyncRevision)
	if err != nil {
		writeError(response, http.StatusInternalServerError, "sync_failed", "sync saved but canonical result could not be loaded")
		return
	}
	writeJSON(response, http.StatusOK, snapshot)
}

func (s *Server) loadSnapshot(ctx context.Context, userID string, after int64) (SyncSnapshot, error) {
	var user userModel
	if err := s.db.WithContext(ctx).Select("sync_revision").First(&user, "id = ?", userID).Error; err != nil {
		return SyncSnapshot{}, err
	}
	var libraryRows []libraryItemModel
	var progressRows []progressModel
	var bookmarkRows []bookmarkModel
	var settingRows []settingModel
	queries := []error{
		s.db.WithContext(ctx).Where("user_id = ? AND revision > ?", userID, after).Order("revision ASC").Find(&libraryRows).Error,
		s.db.WithContext(ctx).Where("user_id = ? AND revision > ?", userID, after).Order("revision ASC").Find(&progressRows).Error,
		s.db.WithContext(ctx).Where("user_id = ? AND revision > ?", userID, after).Order("revision ASC").Find(&bookmarkRows).Error,
		s.db.WithContext(ctx).Where("user_id = ? AND revision > ?", userID, after).Order("revision ASC").Find(&settingRows).Error,
	}
	for _, err := range queries {
		if err != nil {
			return SyncSnapshot{}, err
		}
	}

	snapshot := SyncSnapshot{
		Revision:  user.SyncRevision,
		Library:   make([]LibraryItem, 0, len(libraryRows)),
		Progress:  make([]Progress, 0, len(progressRows)),
		Bookmarks: make([]Bookmark, 0, len(bookmarkRows)),
		Settings:  make([]Setting, 0, len(settingRows)),
	}
	for _, row := range libraryRows {
		snapshot.Library = append(snapshot.Library, libraryToAPI(row))
	}
	for _, row := range progressRows {
		snapshot.Progress = append(snapshot.Progress, Progress{
			BookKey: row.BookKey, ChapterIndex: row.ChapterIndex, ScrollRatio: row.ScrollRatio,
			ChapterTitle: row.ChapterTitle, Deleted: row.Deleted, Revision: row.Revision, UpdatedAt: row.UpdatedAt,
		})
	}
	for _, row := range bookmarkRows {
		snapshot.Bookmarks = append(snapshot.Bookmarks, Bookmark{
			ID: row.ID, BookKey: row.BookKey, ChapterIndex: row.ChapterIndex, ScrollRatio: row.ScrollRatio,
			Title: row.Title, Note: row.Note, Deleted: row.Deleted, Revision: row.Revision,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	for _, row := range settingRows {
		snapshot.Settings = append(snapshot.Settings, Setting{
			Key: row.Key, Value: row.Value, Deleted: row.Deleted, Revision: row.Revision, UpdatedAt: row.UpdatedAt,
		})
	}
	return snapshot, nil
}

func validateSyncPayload(payload SyncPayload) error {
	for _, item := range payload.Library {
		if err := validateBookKey(item.BookKey); err != nil {
			return err
		}
		if !item.Deleted && strings.TrimSpace(item.Title) == "" {
			return errors.New("library title is required")
		}
		if len([]rune(item.Title)) > 256 || len([]rune(item.Author)) > 128 || len([]rune(item.FileName)) > 512 {
			return errors.New("library metadata is too long")
		}
		if item.FileSize < 0 {
			return errors.New("fileSize must not be negative")
		}
	}
	for _, progress := range payload.Progress {
		if err := validateBookKey(progress.BookKey); err != nil {
			return err
		}
		if progress.ChapterIndex < 0 || progress.ScrollRatio < 0 || progress.ScrollRatio > 1 {
			return errors.New("progress position is outside the valid range")
		}
	}
	for _, bookmark := range payload.Bookmarks {
		if err := validateBookKey(bookmark.BookKey); err != nil {
			return err
		}
		if bookmark.ChapterIndex < 0 || bookmark.ScrollRatio < 0 || bookmark.ScrollRatio > 1 {
			return errors.New("bookmark position is outside the valid range")
		}
		if len([]rune(bookmark.Title)) > 256 || len([]rune(bookmark.Note)) > 2000 || len(bookmark.ID) > 64 {
			return errors.New("bookmark content is too long")
		}
	}
	for _, setting := range payload.Settings {
		if !isSyncableSettingKey(setting.Key) {
			return errors.New("setting key is not allowed")
		}
		if len(setting.Value) > 64<<10 {
			return errors.New("setting value is too large")
		}
		if !setting.Deleted && !json.Valid([]byte(setting.Value)) {
			return errors.New("setting value must be valid JSON")
		}
	}
	return nil
}

// isSyncableSettingKey 是配置同步协议的固定白名单。
// 不允许任意偏好键，避免路径、令牌或未来仅限本机的敏感配置被客户端意外上传。
func isSyncableSettingKey(key string) bool {
	switch key {
	case "showLogo", "showTooltip", "reader.settings.v1",
		"app.themeChoice.v1", "app.customTheme.v1", "app.localeChoice.v1":
		return true
	default:
		return false
	}
}

func validateBookKey(bookKey string) error {
	length := len(bookKey)
	if length == 0 || length > 128 {
		return errors.New("bookKey must contain 1 to 128 characters")
	}
	return nil
}

func parseRevision(value string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	revision, err := strconv.ParseInt(value, 10, 64)
	if err != nil || revision < 0 {
		return 0, errors.New("invalid revision")
	}
	return revision, nil
}

func libraryToAPI(row libraryItemModel) LibraryItem {
	return LibraryItem{
		BookKey: row.BookKey, Title: row.Title, Author: row.Author, Category: row.Category, FileName: row.FileName,
		FileSize: row.FileSize, ContentHash: row.ContentHash,
		ContentAvailable: row.StorageKey != "" && !row.Deleted,
		Encoding:         row.Encoding, ChapterCount: row.ChapterCount,
		Public:  boolPointer(!row.Private),
		Deleted: row.Deleted, Revision: row.Revision, UpdatedAt: row.UpdatedAt,
	}
}

// boolPointer 始终把服务端规范值写回协议，客户端因而可以区分缺省兼容与明确私有。
func boolPointer(value bool) *bool { return &value }
