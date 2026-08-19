package syncserver

import (
	"testing"

	booksvc "novelreader/internal/services/book"
)

func TestMakeChapterRowsUsesStableIndexesAndRuneLengths(t *testing.T) {
	volume := "第一卷"
	document := booksvc.Document{Chapters: []booksvc.Chapter{
		{ID: 9, Title: "第一章", Volume: &volume, Body: "阿蒙出发"},
		{ID: 12, Title: "第二章", Body: "hello 世界"},
	}}

	rows := makeChapterRows("user-1", "book-1", document)
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].ChapterIndex != 0 || rows[1].ChapterIndex != 1 {
		t.Fatalf("chapter indexes must follow array order: %#v", rows)
	}
	if rows[0].BodyLength != 4 || rows[1].BodyLength != 8 {
		t.Fatalf("body length must count Unicode code points: %d, %d", rows[0].BodyLength, rows[1].BodyLength)
	}
	if rows[0].Volume == nil || *rows[0].Volume != volume {
		t.Fatalf("volume was not preserved: %#v", rows[0].Volume)
	}
}

func TestValidateSyncPayloadAcceptsOnlyWhitelistedJSONSettings(t *testing.T) {
	valid := SyncPayload{Settings: []Setting{{Key: "reader.settings.v1", Value: `{"fontSize":19}`}}}
	if err := validateSyncPayload(valid); err != nil {
		t.Fatalf("valid setting was rejected: %v", err)
	}
	invalidKey := SyncPayload{Settings: []Setting{{Key: "reader.lastBook.v1", Value: `"/private/path"`}}}
	if err := validateSyncPayload(invalidKey); err == nil {
		t.Fatal("device-local path setting must be rejected")
	}
	invalidJSON := SyncPayload{Settings: []Setting{{Key: "showLogo", Value: `not-json`}}}
	if err := validateSyncPayload(invalidJSON); err == nil {
		t.Fatal("invalid JSON setting must be rejected")
	}
}
