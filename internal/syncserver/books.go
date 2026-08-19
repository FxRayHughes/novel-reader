package syncserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	booksvc "novelreader/internal/services/book"

	"gorm.io/gorm"
)

func (s *Server) handleUploadBook(response http.ResponseWriter, request *http.Request) {
	serverConfig, err := loadServerConfig(s.db.WithContext(request.Context()))
	if err != nil {
		writeError(response, http.StatusInternalServerError, "config_failed", "unable to load upload limit")
		return
	}
	maxUploadBytes := int64(serverConfig.MaxUploadMB) << 20
	request.Body = http.MaxBytesReader(response, request.Body, maxUploadBytes+(2<<20))
	if err := request.ParseMultipartForm(1 << 20); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_upload", "invalid multipart upload or file too large")
		return
	}
	file, header, err := request.FormFile("file")
	if err != nil {
		writeError(response, http.StatusBadRequest, "file_required", "multipart field file is required")
		return
	}
	defer file.Close()
	if strings.ToLower(filepath.Ext(header.Filename)) != ".txt" {
		writeError(response, http.StatusBadRequest, "txt_required", "only .txt files are supported")
		return
	}

	account := accountFromContext(request.Context())
	userDirectory := filepath.Join(s.config.BookStoragePath, account.UserID)
	if err := os.MkdirAll(userDirectory, 0o750); err != nil {
		writeError(response, http.StatusInternalServerError, "storage_failed", "unable to prepare book storage")
		return
	}
	// 临时文件保留 .txt 后缀，复用桌面端读取服务的扩展名、编码和大小校验。
	temporary, err := os.CreateTemp(userDirectory, ".upload-*.txt")
	if err != nil {
		writeError(response, http.StatusInternalServerError, "storage_failed", "unable to create upload file")
		return
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(temporary, hasher), io.LimitReader(file, maxUploadBytes+1))
	closeErr := temporary.Close()
	if copyErr != nil || closeErr != nil {
		writeError(response, http.StatusInternalServerError, "storage_failed", "unable to save uploaded book")
		return
	}
	if written > maxUploadBytes {
		writeError(response, http.StatusRequestEntityTooLarge, "book_too_large", "uploaded book exceeds the configured size limit")
		return
	}
	contentHash := hex.EncodeToString(hasher.Sum(nil))
	bookKey := strings.TrimSpace(request.FormValue("bookKey"))
	if bookKey == "" {
		bookKey = contentHash
	}
	if err := validateBookKey(bookKey); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_book_key", err.Error())
		return
	}
	title := strings.TrimSpace(request.FormValue("title"))
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename))
	}
	author := strings.TrimSpace(request.FormValue("author"))
	category := strings.TrimSpace(request.FormValue("category"))
	public := true
	publicProvided := false
	// 老客户端没有 public 字段，服务端必须继续按默认公开处理；只有合法的显式 false 才设为私有。
	if rawPublic := strings.TrimSpace(request.FormValue("public")); rawPublic != "" {
		publicProvided = true
		parsedPublic, parseErr := strconv.ParseBool(rawPublic)
		if parseErr != nil {
			writeError(response, http.StatusBadRequest, "invalid_visibility", "public must be true or false")
			return
		}
		public = parsedPublic
	}
	if len([]rune(title)) > 256 || len([]rune(author)) > 128 || len([]rune(category)) > 80 || len([]rune(filepath.Base(header.Filename))) > 512 {
		writeError(response, http.StatusBadRequest, "metadata_too_long", "title, author or file name is too long")
		return
	}

	// 上传阶段只解析一次；后续目录和阅读接口只读取 PostgreSQL 中的结构化章节。
	document, err := booksvc.New().ReadWithLimit(request.Context(), temporaryPath, maxUploadBytes)
	if err != nil {
		s.logger.Warn("parse uploaded book", "error", err, "userID", account.UserID, "bookKey", bookKey)
		writeError(response, http.StatusUnprocessableEntity, "book_parse_failed", "unable to decode or split uploaded book")
		return
	}
	chapterRows := makeChapterRows(account.UserID, bookKey, document)

	// 内容哈希进入文件名，使替换上传不会覆盖旧文件；数据库提交失败时可安全删除新文件并继续使用旧版本。
	storageName := hashStorageName(bookKey+"|"+contentHash) + ".txt"
	storageKey := filepath.Join(account.UserID, storageName)
	finalPath := filepath.Join(s.config.BookStoragePath, storageKey)
	createdFile := false
	finalInfo, statErr := os.Stat(finalPath)
	if errors.Is(statErr, os.ErrNotExist) {
		if err := os.Chmod(temporaryPath, 0o640); err != nil {
			writeError(response, http.StatusInternalServerError, "storage_failed", "unable to secure uploaded book")
			return
		}
		if err := os.Rename(temporaryPath, finalPath); err != nil {
			writeError(response, http.StatusInternalServerError, "storage_failed", "unable to finalize uploaded book")
			return
		}
		createdFile = true
	} else if statErr != nil || !finalInfo.Mode().IsRegular() {
		writeError(response, http.StatusInternalServerError, "storage_failed", "unable to finalize uploaded book")
		return
	}

	var saved libraryItemModel
	var previousStorageKey string
	err = s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		// 用户 revision 行同时充当轻量写锁，确保并发替换时后提交者能看到并清理前一版本文件。
		revision, err := nextRevision(transaction, account.UserID)
		if err != nil {
			return err
		}
		var previous libraryItemModel
		if findErr := transaction.First(&previous, "user_id = ? AND book_key = ?", account.UserID, bookKey).Error; findErr == nil {
			previousStorageKey = previous.StorageKey
			if !publicProvided {
				// 老客户端替换正文时不能把用户已经设为私有的书重新公开。
				public = !previous.Private
			}
		} else if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		saved = libraryItemModel{
			UserID: account.UserID, BookKey: bookKey, Title: title, Author: author, Category: category,
			FileName: filepath.Base(header.Filename), FileSize: written, ContentHash: contentHash,
			StorageKey: storageKey, Encoding: document.Encoding, ChapterCount: len(chapterRows),
			Private: !public, Deleted: false, Revision: revision, UpdatedAt: unixMilliNow(),
		}
		if err := transaction.Save(&saved).Error; err != nil {
			return err
		}
		if err := transaction.Where("user_id = ? AND book_key = ?", account.UserID, bookKey).Delete(&bookChapterModel{}).Error; err != nil {
			return err
		}
		if len(chapterRows) > 0 {
			// 分批插入避免长篇小说产生超出 PostgreSQL 参数上限的单条 SQL。
			if err := transaction.CreateInBatches(chapterRows, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if createdFile {
			s.removeStoredBook(storageKey)
		}
		s.logger.Error("save uploaded book metadata", "error", err, "userID", account.UserID)
		writeError(response, http.StatusInternalServerError, "upload_failed", "unable to save uploaded book and chapters")
		return
	}
	if previousStorageKey != "" && previousStorageKey != storageKey {
		s.removeStoredBookIfUnreferenced(request.Context(), previousStorageKey)
	}
	writeJSON(response, http.StatusCreated, libraryToAPI(saved))
}

func (s *Server) handleListChapters(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	bookKey := request.PathValue("bookKey")
	var book libraryItemModel
	if err := s.db.WithContext(request.Context()).First(&book,
		"user_id = ? AND book_key = ? AND deleted = false", account.UserID, bookKey).Error; err != nil {
		writeError(response, http.StatusNotFound, "book_not_found", "book was not found")
		return
	}
	var rows []bookChapterModel
	if err := s.db.WithContext(request.Context()).Where("user_id = ? AND book_key = ?", account.UserID, bookKey).
		Order("chapter_index ASC").Find(&rows).Error; err != nil {
		writeError(response, http.StatusInternalServerError, "chapters_failed", "unable to load chapter list")
		return
	}
	chapters := make([]ChapterSummary, 0, len(rows))
	for _, row := range rows {
		chapters = append(chapters, ChapterSummary{Index: row.ChapterIndex, Title: row.Title, Volume: row.Volume, BodyLength: row.BodyLength})
	}
	writeJSON(response, http.StatusOK, map[string]any{"bookKey": book.BookKey, "chapterCount": book.ChapterCount, "chapters": chapters})
}

func (s *Server) handleGetChapter(response http.ResponseWriter, request *http.Request) {
	chapterIndex, err := strconv.Atoi(request.PathValue("chapterIndex"))
	if err != nil || chapterIndex < 0 {
		writeError(response, http.StatusBadRequest, "invalid_chapter_index", "chapterIndex must be a non-negative integer")
		return
	}
	account := accountFromContext(request.Context())
	var row bookChapterModel
	if err := s.db.WithContext(request.Context()).First(&row,
		"user_id = ? AND book_key = ? AND chapter_index = ?", account.UserID, request.PathValue("bookKey"), chapterIndex).Error; err != nil {
		writeError(response, http.StatusNotFound, "chapter_not_found", "chapter was not found")
		return
	}
	writeJSON(response, http.StatusOK, BookChapter{
		Index: row.ChapterIndex, Title: row.Title, Volume: row.Volume, Body: row.Body, BodyLength: row.BodyLength,
	})
}

func (s *Server) handleDownloadBook(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	bookKey := request.PathValue("bookKey")
	var book libraryItemModel
	if err := s.db.WithContext(request.Context()).First(&book,
		"user_id = ? AND book_key = ? AND deleted = false AND storage_key <> ''", account.UserID, bookKey).Error; err != nil {
		writeError(response, http.StatusNotFound, "book_not_found", "uploaded book was not found")
		return
	}
	path, err := s.resolveStorageKey(book.StorageKey)
	if err != nil {
		writeError(response, http.StatusInternalServerError, "invalid_storage_key", "stored book path is invalid")
		return
	}
	response.Header().Set("Content-Type", "text/plain; charset=binary")
	response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": book.FileName}))
	http.ServeFile(response, request, path)
}

func (s *Server) handleDeleteBook(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	bookKey := request.PathValue("bookKey")
	if err := validateBookKey(bookKey); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_book_key", err.Error())
		return
	}
	var storageKey string
	err := s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		var book libraryItemModel
		if err := transaction.First(&book, "user_id = ? AND book_key = ?", account.UserID, bookKey).Error; err != nil {
			return err
		}
		storageKey = book.StorageKey
		revision, err := nextRevision(transaction, account.UserID)
		if err != nil {
			return err
		}
		book.Deleted = true
		book.StorageKey = ""
		book.Revision = revision
		book.UpdatedAt = unixMilliNow()
		if err := transaction.Save(&book).Error; err != nil {
			return err
		}
		// 书籍墓碑保留在书架表中，体积较大的章节正文则立即释放。
		return transaction.Where("user_id = ? AND book_key = ?", account.UserID, bookKey).Delete(&bookChapterModel{}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(response, http.StatusNotFound, "book_not_found", "book was not found")
		return
	}
	if err != nil {
		writeError(response, http.StatusInternalServerError, "delete_failed", "unable to delete book")
		return
	}
	if storageKey != "" {
		s.removeStoredBookIfUnreferenced(request.Context(), storageKey)
	}
	response.WriteHeader(http.StatusNoContent)
}

// makeChapterRows 将解析器数组下标固化为协议章节序号，避免依赖未来可能变化的解析器内部 ID。
func makeChapterRows(userID string, bookKey string, document booksvc.Document) []bookChapterModel {
	rows := make([]bookChapterModel, 0, len(document.Chapters))
	for chapterIndex, chapter := range document.Chapters {
		rows = append(rows, bookChapterModel{
			UserID: userID, BookKey: bookKey, ChapterIndex: chapterIndex, Title: chapter.Title,
			Volume: chapter.Volume, Body: chapter.Body, BodyLength: utf8.RuneCountInString(chapter.Body),
		})
	}
	return rows
}

func (s *Server) resolveStorageKey(storageKey string) (string, error) {
	root, err := filepath.Abs(s.config.BookStoragePath)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.Abs(filepath.Join(root, storageKey))
	if err != nil {
		return "", err
	}
	if resolved != root && !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("storage path escapes root")
	}
	return resolved, nil
}

func (s *Server) removeStoredBook(storageKey string) {
	path, err := s.resolveStorageKey(storageKey)
	if err != nil {
		s.logger.Warn("refused to remove invalid storage key", "storageKey", storageKey)
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logger.Warn("remove stored book", "error", err, "storageKey", storageKey)
	}
}

// removeStoredBookIfUnreferenced 保护书集加入产生的共享文件；仅最后一个活跃书架引用消失后才删除正文。
func (s *Server) removeStoredBookIfUnreferenced(ctx context.Context, storageKey string) {
	var references int64
	if err := s.db.WithContext(ctx).Model(&libraryItemModel{}).
		Where("storage_key = ? AND deleted = false", storageKey).Count(&references).Error; err != nil {
		s.logger.Warn("count stored book references", "error", err, "storageKey", storageKey)
		return
	}
	if references == 0 {
		s.removeStoredBook(storageKey)
	}
}

func hashStorageName(bookKey string) string {
	digest := sha256.Sum256([]byte(bookKey))
	return hex.EncodeToString(digest[:])
}
