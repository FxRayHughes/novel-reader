package syncserver

import (
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"
)

// handleListCatalog 返回所有启用账户公开上传的书籍，并按当前账户标注是否已经加入个人书架。
func (s *Server) handleListCatalog(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	query := strings.TrimSpace(request.URL.Query().Get("query"))
	category := strings.TrimSpace(request.URL.Query().Get("category"))
	includeWeb := request.URL.Query().Get("includeWeb") == "true"
	var books []libraryItemModel
	activeUsers := s.db.WithContext(request.Context()).Model(&userModel{}).
		Select("id").Where("disabled = false")
	databaseQuery := s.db.WithContext(request.Context()).
		Where("private = false AND deleted = false AND storage_key <> '' AND user_id IN (?)", activeUsers)
	if query != "" {
		like := "%" + query + "%"
		databaseQuery = databaseQuery.Where("title ILIKE ? OR author ILIKE ?", like, like)
	}
	if category != "" {
		databaseQuery = databaseQuery.Where("category = ?", category)
	}
	if err := databaseQuery.
		Order("updated_at DESC").Find(&books).Error; err != nil {
		writeError(response, http.StatusInternalServerError, "catalog_failed", "unable to load catalog")
		return
	}

	userIDs := make([]string, 0, len(books))
	bookKeys := make([]string, 0, len(books))
	for _, book := range books {
		userIDs = append(userIDs, book.UserID)
		bookKeys = append(bookKeys, book.BookKey)
	}
	var users []userModel
	if len(userIDs) > 0 {
		if err := s.db.WithContext(request.Context()).Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			writeError(response, http.StatusInternalServerError, "catalog_failed", "unable to load catalog owners")
			return
		}
	}
	ownerNames := make(map[string]string, len(users))
	for _, user := range users {
		ownerNames[user.ID] = user.DisplayName
	}
	var existing []libraryItemModel
	if len(bookKeys) > 0 {
		if err := s.db.WithContext(request.Context()).Select("book_key").
			Where("user_id = ? AND deleted = false AND book_key IN ?", account.UserID, bookKeys).
			Find(&existing).Error; err != nil {
			writeError(response, http.StatusInternalServerError, "catalog_failed", "unable to inspect personal library")
			return
		}
	}
	inLibrary := make(map[string]struct{}, len(existing))
	for _, book := range existing {
		inLibrary[book.BookKey] = struct{}{}
	}

	items := make([]CatalogBook, 0, len(books)+20)
	itemKeys := make(map[string]struct{}, len(books)+20)
	for _, book := range books {
		_, added := inLibrary[book.BookKey]
		items = append(items, CatalogBook{
			OwnerID: book.UserID, OwnerDisplayName: ownerNames[book.UserID], BookKey: book.BookKey,
			Title: book.Title, Author: book.Author, Category: book.Category, FileSize: book.FileSize, Encoding: book.Encoding,
			ChapterCount: book.ChapterCount, UploadedAt: book.UpdatedAt,
			InLibrary: added, OwnedByMe: book.UserID == account.UserID,
		})
		itemKeys[book.BookKey] = struct{}{}
	}
	// 网页书目默认由桌面客户端直连读取；includeWeb 仅为旧客户端保留显式兼容入口。
	if includeWeb {
		webBooks, err := s.listWebCatalog(request.Context(), query, category)
		if err != nil {
			s.logger.Warn("load web catalog", "error", err, "query", query, "category", category)
		} else {
			for index := range webBooks {
				// 已从网页源物化的书籍优先展示数据库记录，避免同一 bookKey 出现两个卡片。
				if _, exists := itemKeys[webBooks[index].BookKey]; exists {
					continue
				}
				_, webBooks[index].InLibrary = inLibrary[webBooks[index].BookKey]
				items = append(items, webBooks[index])
				itemKeys[webBooks[index].BookKey] = struct{}{}
			}
		}
	}
	writeJSON(response, http.StatusOK, items)
}

// handleListCatalogCategories 返回稳定分类集合，前端无需抓取网页或硬编码站点路由。
func (s *Server) handleListCatalogCategories(response http.ResponseWriter, _ *http.Request) {
	writeJSON(response, http.StatusOK, []string{"玄幻", "奇幻", "武侠", "仙侠", "都市", "历史", "军事", "游戏", "科幻", "灵异", "竞技", "二次元", "其他"})
}

// handleAddCatalogBook 把公开书籍加入当前账户；正文文件可共享，但章节按账户复制以维持原有隔离协议。
func (s *Server) handleAddCatalogBook(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	ownerID := request.PathValue("ownerID")
	bookKey := request.PathValue("bookKey")
	if ownerID == "" {
		writeError(response, http.StatusBadRequest, "owner_required", "ownerID is required")
		return
	}
	if err := validateBookKey(bookKey); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_book_key", err.Error())
		return
	}
	if ownerID == "zxcs" {
		var cached libraryItemModel
		cacheErr := s.db.WithContext(request.Context()).First(&cached,
			"book_key = ? AND private = false AND deleted = false AND storage_key <> ''", bookKey).Error
		if cacheErr == nil {
			// 网页书源只物化一次；后续用户走现有章节复制流程并共享同一正文文件。
			ownerID = cached.UserID
		} else if errors.Is(cacheErr, gorm.ErrRecordNotFound) {
			item, err := s.importWebBook(request.Context(), account, bookKey)
			if err != nil {
				s.logger.Error("import web catalog book", "error", err, "userID", account.UserID, "bookKey", bookKey)
				writeError(response, http.StatusBadGateway, "web_book_import_failed", "unable to download or import web book")
				return
			}
			writeJSON(response, http.StatusOK, item)
			return
		} else {
			writeError(response, http.StatusInternalServerError, "catalog_cache_failed", "unable to inspect catalog cache")
			return
		}
	}

	var saved libraryItemModel
	err := s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		var source libraryItemModel
		if err := transaction.First(&source,
			"user_id = ? AND book_key = ? AND private = false AND deleted = false AND storage_key <> ''",
			ownerID, bookKey).Error; err != nil {
			return err
		}
		if err := transaction.First(&saved, "user_id = ? AND book_key = ? AND deleted = false", account.UserID, bookKey).Error; err == nil {
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		revision, err := nextRevision(transaction, account.UserID)
		if err != nil {
			return err
		}
		saved = source
		saved.UserID = account.UserID
		// 从书集加入的新记录遵循“默认公开”，用户可随后在个人书架单独切换为私有。
		saved.Private = false
		saved.Deleted = false
		saved.Revision = revision
		saved.UpdatedAt = unixMilliNow()
		if err := transaction.Save(&saved).Error; err != nil {
			return err
		}
		if err := transaction.Where("user_id = ? AND book_key = ?", account.UserID, bookKey).
			Delete(&bookChapterModel{}).Error; err != nil {
			return err
		}
		var sourceChapters []bookChapterModel
		if err := transaction.Where("user_id = ? AND book_key = ?", ownerID, bookKey).
			Order("chapter_index ASC").Find(&sourceChapters).Error; err != nil {
			return err
		}
		for index := range sourceChapters {
			sourceChapters[index].UserID = account.UserID
		}
		if len(sourceChapters) > 0 {
			// 长篇小说继续分批插入，避免书集加入操作触发 PostgreSQL 参数数量上限。
			if err := transaction.CreateInBatches(sourceChapters, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(response, http.StatusNotFound, "catalog_book_not_found", "public catalog book was not found")
		return
	}
	if err != nil {
		s.logger.Error("add catalog book", "error", err, "userID", account.UserID, "ownerID", ownerID, "bookKey", bookKey)
		writeError(response, http.StatusInternalServerError, "catalog_add_failed", "unable to add catalog book")
		return
	}
	writeJSON(response, http.StatusOK, libraryToAPI(saved))
}
