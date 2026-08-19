package syncserver

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestUploadPersistsChapters 仅在显式提供测试数据库时运行，避免普通单元测试误用开发库。
func TestUploadPersistsChapters(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("SYNC_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("SYNC_TEST_DATABASE_URL is not set")
	}
	service, err := New(Config{
		Address: ":0", DatabaseURL: databaseURL, BookStoragePath: t.TempDir(),
		InitialMaxUploadMB: 2, InitialAllowRegistration: true,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("start test server: %v", err)
	}
	defer service.Close()
	server := httptest.NewServer(service.Handler())
	defer server.Close()

	registerBody := `{"displayName":"Reader"}`
	registerResponse := doRequest(t, http.MethodPost, server.URL+"/v1/auth/register", "", strings.NewReader(registerBody), "application/json")
	defer registerResponse.Body.Close()
	if registerResponse.StatusCode != http.StatusCreated {
		t.Fatalf("register returned %d: %s", registerResponse.StatusCode, readBody(t, registerResponse))
	}
	var registered registrationResponse
	decodeResponse(t, registerResponse, &registered)
	defer cleanupIntegrationAccount(service, registered.Account.ID)

	uploadBody := &bytes.Buffer{}
	writer := multipart.NewWriter(uploadBody)
	filePart, err := writer.CreateFormFile("file", "sample.txt")
	if err != nil {
		t.Fatalf("create upload part: %v", err)
	}
	_, _ = io.WriteString(filePart, "第一章 初见\n这是第一章正文。\n第二章 远行\n这是第二章正文。\n")
	_ = writer.WriteField("bookKey", "integration-book")
	_ = writer.WriteField("title", "测试小说")
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart body: %v", err)
	}
	uploadResponse := doRequest(t, http.MethodPost, server.URL+"/v1/books", registered.UserKey, uploadBody, writer.FormDataContentType())
	defer uploadResponse.Body.Close()
	if uploadResponse.StatusCode != http.StatusCreated {
		t.Fatalf("upload returned %d: %s", uploadResponse.StatusCode, readBody(t, uploadResponse))
	}
	var uploaded LibraryItem
	decodeResponse(t, uploadResponse, &uploaded)
	if uploaded.ChapterCount != 2 || uploaded.Encoding != "UTF-8" {
		t.Fatalf("unexpected parsed metadata: %#v", uploaded)
	}
	if uploaded.Public == nil || !*uploaded.Public {
		t.Fatalf("uploads without an explicit visibility must default to public: %#v", uploaded.Public)
	}

	secondRegisterResponse := doRequest(t, http.MethodPost, server.URL+"/v1/auth/register", "", strings.NewReader(`{"displayName":"Second Reader"}`), "application/json")
	defer secondRegisterResponse.Body.Close()
	if secondRegisterResponse.StatusCode != http.StatusCreated {
		t.Fatalf("second register returned %d: %s", secondRegisterResponse.StatusCode, readBody(t, secondRegisterResponse))
	}
	var second registrationResponse
	decodeResponse(t, secondRegisterResponse, &second)
	defer cleanupIntegrationAccount(service, second.Account.ID)

	catalogResponse := doRequest(t, http.MethodGet, server.URL+"/v1/catalog/books", second.UserKey, nil, "")
	defer catalogResponse.Body.Close()
	if catalogResponse.StatusCode != http.StatusOK {
		t.Fatalf("catalog returned %d: %s", catalogResponse.StatusCode, readBody(t, catalogResponse))
	}
	var catalog []CatalogBook
	decodeResponse(t, catalogResponse, &catalog)
	foundCatalogBook := false
	for _, item := range catalog {
		if item.OwnerID == registered.Account.ID && item.BookKey == "integration-book" && !item.InLibrary {
			foundCatalogBook = true
			break
		}
	}
	if !foundCatalogBook {
		t.Fatalf("unexpected catalog: %#v", catalog)
	}

	addResponse := doRequest(t, http.MethodPost,
		server.URL+"/v1/catalog/books/"+registered.Account.ID+"/integration-book/add", second.UserKey, nil, "")
	defer addResponse.Body.Close()
	if addResponse.StatusCode != http.StatusOK {
		t.Fatalf("add catalog book returned %d: %s", addResponse.StatusCode, readBody(t, addResponse))
	}

	listResponse := doRequest(t, http.MethodGet, server.URL+"/v1/books/integration-book/chapters", registered.UserKey, nil, "")
	defer listResponse.Body.Close()
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list chapters returned %d: %s", listResponse.StatusCode, readBody(t, listResponse))
	}
	var chapterList struct {
		ChapterCount int              `json:"chapterCount"`
		Chapters     []ChapterSummary `json:"chapters"`
	}
	decodeResponse(t, listResponse, &chapterList)
	if chapterList.ChapterCount != 2 || len(chapterList.Chapters) != 2 {
		t.Fatalf("unexpected chapter list: %#v", chapterList)
	}

	chapterResponse := doRequest(t, http.MethodGet, server.URL+"/v1/books/integration-book/chapters/1", registered.UserKey, nil, "")
	defer chapterResponse.Body.Close()
	if chapterResponse.StatusCode != http.StatusOK {
		t.Fatalf("get chapter returned %d: %s", chapterResponse.StatusCode, readBody(t, chapterResponse))
	}
	var chapter BookChapter
	decodeResponse(t, chapterResponse, &chapter)
	if chapter.Title != "第二章 远行" || !strings.Contains(chapter.Body, "第二章正文") {
		t.Fatalf("unexpected chapter: %#v", chapter)
	}

	deleteResponse := doRequest(t, http.MethodDelete, server.URL+"/v1/books/integration-book", registered.UserKey, nil, "")
	defer deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete returned %d: %s", deleteResponse.StatusCode, readBody(t, deleteResponse))
	}
	// 源用户删除后，加入者共享的正文文件和账户内章节副本必须继续可用。
	sharedContentResponse := doRequest(t, http.MethodGet, server.URL+"/v1/books/integration-book/content", second.UserKey, nil, "")
	defer sharedContentResponse.Body.Close()
	if sharedContentResponse.StatusCode != http.StatusOK {
		t.Fatalf("shared content returned %d: %s", sharedContentResponse.StatusCode, readBody(t, sharedContentResponse))
	}
	var remaining int64
	if err := service.db.Model(&bookChapterModel{}).Where("user_id = ? AND book_key = ?", registered.Account.ID, "integration-book").Count(&remaining).Error; err != nil {
		t.Fatalf("count remaining chapters: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected deleted chapters, got %d", remaining)
	}
}

func doRequest(t *testing.T, method string, url string, token string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, target any) {
	t.Helper()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return string(content)
}

// cleanupIntegrationAccount 清除测试账户的所有行；模型未声明级联外键，因此必须按子表顺序显式删除。
func cleanupIntegrationAccount(service *Server, userID string) {
	_ = service.db.Where("user_id = ?", userID).Delete(&bookChapterModel{}).Error
	_ = service.db.Where("user_id = ?", userID).Delete(&bookmarkModel{}).Error
	_ = service.db.Where("user_id = ?", userID).Delete(&progressModel{}).Error
	_ = service.db.Where("user_id = ?", userID).Delete(&settingModel{}).Error
	_ = service.db.Where("user_id = ?", userID).Delete(&libraryItemModel{}).Error
	_ = service.db.Where("user_id = ?", userID).Delete(&accessKeyModel{}).Error
	_ = service.db.Where("id = ?", userID).Delete(&userModel{}).Error
}
