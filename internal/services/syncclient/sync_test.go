package syncclient

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"novelreader/internal/services/library"
	"novelreader/internal/storage"
)

func TestNormaliseServerURL(t *testing.T) {
	value, err := normaliseServerURL(" https://reader.example.com/base/ ")
	if err != nil || value != "https://reader.example.com/base" {
		t.Fatalf("unexpected normalized URL %q, %v", value, err)
	}
	if _, err := normaliseServerURL("file:///tmp/server"); err == nil {
		t.Fatal("file URL must be rejected")
	}
}

// TestConnectStartsFromZeroRevision 防止新设备直接采用账户服务端游标而跳过既有书架。
func TestConnectStartsFromZeroRevision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/me":
			if request.Header.Get("Authorization") != "Bearer shared-key" {
				http.Error(response, "unauthorized", http.StatusUnauthorized)
				return
			}
			writeTestJSON(response, accountResponse{ID: "account-1", DisplayName: "Reader", IsAdmin: true, Revision: 42})
		case "/v1/config/public":
			writeTestJSON(response, PublicServerConfig{
				RegistrationEnabled: true, MaxUploadMB: 256,
				MinSyncIntervalMinutes: 10, MaxSyncIntervalMinutes: 120,
			})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	database, err := storage.Open(filepath.Join(t.TempDir(), "connect.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer database.Close()
	service := New(storage.NewHolder(database), slog.New(slog.NewTextHandler(io.Discard, nil)))
	status, err := service.Connect(context.Background(), server.URL, "shared-key")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if !status.Connected || !status.IsAdmin || status.Revision != 0 || status.IntervalMinutes != 15 {
		t.Fatalf("unexpected status: %#v", status)
	}
	var profile storage.SyncProfile
	if err := database.GORM.First(&profile, "id = ?", 1).Error; err != nil {
		t.Fatalf("load profile: %v", err)
	}
	if profile.UserKey != "shared-key" || profile.Revision != 0 {
		t.Fatalf("new device profile must bootstrap from revision zero: %#v", profile)
	}
}

func TestFullSyncUploadsLocalBookAndSettings(t *testing.T) {
	var stateMu sync.Mutex
	var uploaded bool
	var uploadedPublic string
	var canonical syncPayload
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && request.URL.Path == "/v1/config/public" {
			writeTestJSON(response, PublicServerConfig{
				RegistrationEnabled: true, MaxUploadMB: 128,
				MinSyncIntervalMinutes: 5, MaxSyncIntervalMinutes: 1440,
			})
			return
		}
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(response, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/v1/books":
			if err := request.ParseMultipartForm(1 << 20); err != nil {
				http.Error(response, err.Error(), http.StatusBadRequest)
				return
			}
			file, _, err := request.FormFile("file")
			if err != nil {
				http.Error(response, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = io.Copy(io.Discard, file)
			_ = file.Close()
			stateMu.Lock()
			uploaded = true
			uploadedPublic = request.FormValue("public")
			stateMu.Unlock()
			response.WriteHeader(http.StatusCreated)
			_, _ = response.Write([]byte(`{}`))
		case request.Method == http.MethodPut && request.URL.Path == "/v1/sync":
			if err := json.NewDecoder(request.Body).Decode(&canonical); err != nil {
				http.Error(response, err.Error(), http.StatusBadRequest)
				return
			}
			writeTestJSON(response, syncSnapshot{Revision: 4})
		case request.Method == http.MethodGet && request.URL.Path == "/v1/sync":
			stateMu.Lock()
			currentUploaded := uploaded
			stateMu.Unlock()
			if !currentUploaded {
				writeTestJSON(response, syncSnapshot{Revision: 0, Library: []libraryItem{}, Progress: []progressItem{}, Bookmarks: []bookmarkItem{}, Settings: []settingItem{}})
				return
			}
			librarySnapshot := canonical.Library
			for index := range librarySnapshot {
				librarySnapshot[index].ContentAvailable = true
			}
			writeTestJSON(response, syncSnapshot{
				Revision: 4, Library: librarySnapshot, Progress: canonical.Progress,
				Bookmarks: canonical.Bookmarks, Settings: canonical.Settings,
			})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	database, err := storage.Open(filepath.Join(t.TempDir(), "sync-client.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer database.Close()
	holder := storage.NewHolder(database)
	bookPath := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 开始\n正文。"), 0o600); err != nil {
		t.Fatalf("write book: %v", err)
	}
	if _, err := library.New(holder).Add(context.Background(), []string{bookPath}); err != nil {
		t.Fatalf("add book: %v", err)
	}
	profile := storage.SyncProfile{
		ID: 1, AccountID: "account-1", ServerURL: server.URL, UserKey: "test-token",
		MinSyncIntervalMinutes: 5, MaxSyncIntervalMinutes: 1440,
		AutoSync: true, IntervalMinutes: 15,
	}
	if err := database.GORM.Save(&profile).Error; err != nil {
		t.Fatalf("save profile: %v", err)
	}
	service := New(holder, slog.New(slog.NewTextHandler(io.Discard, nil)))
	result, err := service.SyncNow(context.Background(), true)
	if err != nil {
		t.Fatalf("full sync: %v", err)
	}
	if result.UploadedBooks != 1 || result.Revision != 4 {
		t.Fatalf("unexpected sync result: %#v", result)
	}
	if len(canonical.Library) != 1 || canonical.Library[0].BookKey == "" {
		t.Fatalf("book identity was not pushed: %#v", canonical.Library)
	}
	if canonical.Library[0].Public == nil || !*canonical.Library[0].Public || uploadedPublic != "true" {
		t.Fatalf("default public visibility was not uploaded: payload=%#v multipart=%q", canonical.Library[0].Public, uploadedPublic)
	}
	if len(canonical.Settings) != 3 {
		t.Fatalf("expected app settings in payload, got %#v", canonical.Settings)
	}
	var saved storage.LibraryBook
	if err := database.GORM.First(&saved, "path = ?", bookPath).Error; err != nil {
		t.Fatalf("reload local book: %v", err)
	}
	if saved.BookKey == "" || saved.ContentHash != saved.BookKey {
		t.Fatalf("stable book identity was not persisted: %#v", saved)
	}
}

func writeTestJSON(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(value)
}
