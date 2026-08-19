package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"novelreader/internal/storage"
)

func TestLibraryLifecycle(t *testing.T) {
	// 使用真实临时 SQLite 验证书架索引生命周期，但正文文件始终留在独立临时目录中。
	database, err := storage.Open(filepath.Join(t.TempDir(), "library-test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = database.Close() }()

	bookPath := filepath.Join(t.TempDir(), "《测试书》（校对版全本）作者：测试作者.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 开始\n正文。"), 0o600); err != nil {
		t.Fatalf("write book: %v", err)
	}

	service := New(storage.NewHolder(database))
	books, err := service.Add(context.Background(), []string{bookPath, bookPath})
	if err != nil {
		t.Fatalf("add book: %v", err)
	}
	if len(books) != 1 || books[0].Title != "测试书" || books[0].Author != "测试作者" {
		t.Fatalf("unexpected books: %#v", books)
	}
	if !books[0].Available {
		t.Fatal("newly added book should be available")
	}
	if books[0].SyncStatus != "local" {
		t.Fatalf("disconnected book should be local, got %q", books[0].SyncStatus)
	}
	if !books[0].Public {
		t.Fatal("new books must default to public")
	}
	if err := database.GORM.Model(&storage.LibraryBook{}).Where("path = ?", bookPath).
		Update("updated_at", int64(1)).Error; err != nil {
		t.Fatalf("seed visibility timestamp: %v", err)
	}
	if err := service.SetVisibility(context.Background(), bookPath, false); err != nil {
		t.Fatalf("set private: %v", err)
	}
	var visibility storage.LibraryBook
	if err := database.GORM.First(&visibility, "path = ?", bookPath).Error; err != nil {
		t.Fatalf("load visibility: %v", err)
	}
	if !visibility.Private || visibility.UpdatedAt <= 1 {
		t.Fatalf("visibility change must mark the book dirty: %#v", visibility)
	}
	if err := database.GORM.Model(&storage.LibraryBook{}).Where("path = ?", bookPath).
		Updates(map[string]any{"book_key": "stable-book", "content_hash": "stable-hash"}).Error; err != nil {
		t.Fatalf("seed sync identity: %v", err)
	}

	if err := service.MarkOpened(context.Background(), bookPath); err != nil {
		t.Fatalf("mark opened: %v", err)
	}
	books, err = service.List(context.Background())
	if err != nil {
		t.Fatalf("list books: %v", err)
	}
	if books[0].LastOpenedAt == 0 {
		t.Fatal("last opened time was not updated")
	}
	var stored storage.LibraryBook
	if err := database.GORM.First(&stored, "path = ?", bookPath).Error; err != nil {
		t.Fatalf("load stored book: %v", err)
	}
	if stored.BookKey != "stable-book" || stored.ContentHash != "stable-hash" {
		t.Fatalf("mark opened must preserve sync identity: %#v", stored)
	}

	if err := os.Remove(bookPath); err != nil {
		t.Fatalf("remove fixture: %v", err)
	}
	books, err = service.List(context.Background())
	if err != nil {
		t.Fatalf("list missing book: %v", err)
	}
	if books[0].Available {
		t.Fatal("missing file should remain indexed but unavailable")
	}

	if err := service.Remove(context.Background(), bookPath); err != nil {
		t.Fatalf("remove book: %v", err)
	}
	books, err = service.List(context.Background())
	if err != nil {
		t.Fatalf("list after removal: %v", err)
	}
	if len(books) != 0 {
		t.Fatalf("books after removal = %#v", books)
	}
}

// TestSyncStatus 覆盖书卡状态协议，防止前端徽标因时间边界或连接状态调整而失真。
func TestSyncStatus(t *testing.T) {
	book := storage.LibraryBook{BookKey: "stable-book", UpdatedAt: 200}
	tests := []struct {
		name    string
		book    storage.LibraryBook
		profile storage.SyncProfile
		want    string
	}{
		{name: "local", book: book, profile: storage.SyncProfile{}, want: "local"},
		{name: "pending identity", book: storage.LibraryBook{UpdatedAt: 100}, profile: storage.SyncProfile{UserKey: "key", LastSuccessAt: 300}, want: "pending"},
		{name: "pending update", book: book, profile: storage.SyncProfile{UserKey: "key", LastSuccessAt: 100}, want: "pending"},
		{name: "synced", book: book, profile: storage.SyncProfile{UserKey: "key", LastSuccessAt: 300}, want: "synced"},
		{name: "failed", book: book, profile: storage.SyncProfile{UserKey: "key", LastSuccessAt: 100, LastError: "offline"}, want: "error"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := syncStatus(test.book, test.profile); got != test.want {
				t.Fatalf("syncStatus() = %q, want %q", got, test.want)
			}
		})
	}
}
