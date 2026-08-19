package syncclient

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	catalogWebBaseURL = "https://zxcs.zip"
	catalogPageSize   = 10
)

var catalogResultPattern = regexp.MustCompile(`href="/book/([0-9]+)\.html"[^>]*>[\s\S]*?<span[^>]*>\s*《([^》]+)》[^<]*作者：([^<\r\n]+)`)

// listWebsiteCatalog 由桌面客户端直接读取公开网页书目；这里只抓元数据，用户加入后才由同步服务下载正文。
func (s *Service) listWebsiteCatalog(ctx context.Context, query string, category string, page int) ([]CatalogBook, error) {
	if page < 1 {
		page = 1
	}
	endpoint := catalogWebBaseURL + "/?page=" + fmt.Sprint(page)
	if query != "" {
		endpoint = catalogWebBaseURL + "/search?q=" + url.QueryEscape(query) + "&page=" + fmt.Sprint(page)
	} else if category != "" {
		endpoint = catalogWebBaseURL + "/category/" + url.PathEscape(category) + "?page=" + fmt.Sprint(page)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "NovelReader/1.0")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("catalog website returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseWebsiteCatalog(string(body), query, category), nil
}

// parseWebsiteCatalog 只接受网站稳定的书籍链接结构，并按站点 ID 去重，避免导航区重复链接生成重复卡片。
func parseWebsiteCatalog(body string, query string, category string) []CatalogBook {
	matches := catalogResultPattern.FindAllStringSubmatch(body, -1)
	items := make([]CatalogBook, 0, min(len(matches), catalogPageSize))
	seen := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		if len(match) < 4 {
			continue
		}
		bookKey := "zxcs:" + match[1]
		if _, exists := seen[bookKey]; exists {
			continue
		}
		seen[bookKey] = struct{}{}
		title := strings.TrimSpace(html.UnescapeString(match[2]))
		author := strings.TrimSpace(html.UnescapeString(match[3]))
		if query != "" && !strings.Contains(strings.ToLower(title+" "+author), strings.ToLower(query)) {
			continue
		}
		items = append(items, CatalogBook{
			OwnerID: "zxcs", OwnerDisplayName: "知轩藏书", BookKey: bookKey,
			Title: title, Author: author, Category: category,
		})
	}
	return items
}
