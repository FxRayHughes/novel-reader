package syncserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	booksvc "novelreader/internal/services/book"

	"gorm.io/gorm"
)

const zxcsBaseURL = "https://zxcs.zip"

var (
	zxcsResultPattern      = regexp.MustCompile(`href="/book/([0-9]+)\.html"[^>]*>[\s\S]*?<span[^>]*>\s*《([^》]+)》[^<]*作者：([^<\r\n]+)`)
	zxcsDownloadPattern    = regexp.MustCompile(`href="(https://download\.zxcs\.zip/[^"]+\.txt)"[^>]*download`)
	zxcsAuthorPattern      = regexp.MustCompile(`【作者】：\s*([^<\r\n]+)`)
	zxcsCategoryPattern    = regexp.MustCompile(`【分类】：\s*<a[^>]*>([^<]+)</a>`)
	zxcsDetailTitlePattern = regexp.MustCompile(`<h2[^>]*>[\s\S]*?<a[^>]*>\s*《([^》]+)》`)
)

// listWebCatalog 只抓取网页书目，不下载正文；bookKey 使用站点稳定 ID，便于加入操作幂等。
func (s *Server) listWebCatalog(ctx context.Context, query string, category string) ([]CatalogBook, error) {
	endpoint := zxcsBaseURL + "/search?q=" + url.QueryEscape(strings.TrimSpace(query))
	if strings.TrimSpace(category) != "" {
		endpoint = zxcsBaseURL + "/category/" + url.PathEscape(strings.TrimSpace(category))
	}
	body, err := fetchWebText(ctx, endpoint, 4<<20)
	if err != nil {
		return nil, err
	}
	matches := zxcsResultPattern.FindAllStringSubmatch(body, -1)
	items := make([]CatalogBook, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		if len(match) < 4 {
			continue
		}
		if _, exists := seen[match[1]]; exists {
			continue
		}
		seen[match[1]] = struct{}{}
		title := strings.TrimSpace(html.UnescapeString(match[2]))
		author := strings.TrimSpace(html.UnescapeString(match[3]))
		if query != "" && !strings.Contains(strings.ToLower(title+" "+author), strings.ToLower(query)) {
			continue
		}
		items = append(items, CatalogBook{
			OwnerID: "zxcs", OwnerDisplayName: "知轩藏书", BookKey: "zxcs:" + match[1],
			Title: title, Author: author, Category: category, OwnedByMe: false,
		})
	}
	return items, nil
}

// importWebBook 按需下载单本 TXT，并复用 Go 解析器完成章节切分；不会把网页源文件保留为独立副本。
func (s *Server) importWebBook(ctx context.Context, account authenticatedAccount, bookKey string) (LibraryItem, error) {
	parts := strings.SplitN(bookKey, ":", 2)
	if len(parts) != 2 || parts[0] != "zxcs" {
		return LibraryItem{}, fmt.Errorf("unsupported web source book key")
	}
	pageURL := zxcsBaseURL + "/book/" + parts[1] + ".html"
	page, err := fetchWebText(ctx, pageURL, 4<<20)
	if err != nil {
		return LibraryItem{}, err
	}
	downloadMatch := zxcsDownloadPattern.FindStringSubmatch(page)
	if len(downloadMatch) < 2 {
		return LibraryItem{}, fmt.Errorf("web source book has no TXT download")
	}
	content, err := fetchWebBytes(ctx, html.UnescapeString(downloadMatch[1]), 512<<20)
	if err != nil {
		return LibraryItem{}, err
	}
	temporary, err := os.CreateTemp(s.config.BookStoragePath, ".web-book-*.txt")
	if err != nil {
		return LibraryItem{}, err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		return LibraryItem{}, err
	}
	if err := temporary.Close(); err != nil {
		return LibraryItem{}, err
	}
	document, err := booksvc.New().ReadWithLimit(ctx, temporaryPath, 512<<20)
	if err != nil {
		return LibraryItem{}, err
	}
	author := firstMatch(zxcsAuthorPattern, page)
	title := firstMatch(zxcsDetailTitlePattern, page)
	category := firstMatch(zxcsCategoryPattern, page)
	if title == "" {
		title = "网页书籍 " + parts[1]
	}
	chapterRows := makeChapterRows(account.UserID, bookKey, document)
	hash := sha256.Sum256(content)
	contentHash := hex.EncodeToString(hash[:])
	storageKey := filepath.Join(account.UserID, hashStorageName(bookKey+"|"+contentHash)+".txt")
	finalPath, err := s.resolveStorageKey(storageKey)
	if err != nil {
		return LibraryItem{}, err
	}
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o750); err != nil {
		return LibraryItem{}, err
	}
	if _, err := os.Stat(finalPath); os.IsNotExist(err) {
		if err := os.WriteFile(finalPath, content, 0o640); err != nil {
			return LibraryItem{}, err
		}
	}
	var saved libraryItemModel
	err = s.db.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		var existing libraryItemModel
		if err := transaction.First(&existing, "user_id = ? AND book_key = ?", account.UserID, bookKey).Error; err == nil && !existing.Deleted {
			saved = existing
			return nil
		}
		revision, err := nextRevision(transaction, account.UserID)
		if err != nil {
			return err
		}
		saved = libraryItemModel{UserID: account.UserID, BookKey: bookKey, Title: title, Author: author, Category: category,
			FileName: title + ".txt", FileSize: int64(len(content)), ContentHash: contentHash, StorageKey: storageKey,
			Encoding: document.Encoding, ChapterCount: len(chapterRows), Private: false, Revision: revision, UpdatedAt: time.Now().UnixMilli()}
		if err := transaction.Save(&saved).Error; err != nil {
			return err
		}
		if err := transaction.Where("user_id = ? AND book_key = ?", account.UserID, bookKey).Delete(&bookChapterModel{}).Error; err != nil {
			return err
		}
		return transaction.CreateInBatches(chapterRows, 100).Error
	})
	if err != nil {
		return LibraryItem{}, err
	}
	return libraryToAPI(saved), nil
}

func fetchWebText(ctx context.Context, endpoint string, limit int64) (string, error) {
	content, err := fetchWebBytes(ctx, endpoint, limit)
	return string(content), err
}

func fetchWebBytes(ctx context.Context, endpoint string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "NovelReader/1.0")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("web source returned HTTP %d", response.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("web source response exceeds safety limit")
	}
	return content, nil
}

func firstMatch(pattern *regexp.Regexp, body string) string {
	match := pattern.FindStringSubmatch(body)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(match[1]))
}
