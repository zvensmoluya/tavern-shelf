package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
)

func TestCopyWorldbookUsesSavedRevisionAndKeepsRules(t *testing.T) {
	ctx := context.Background()
	shelf, err := Open(Options{DataDir: t.TempDir(), TransferBindHost: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer shelf.Close()
	raw := `{"spec":"chara_card_v2","data":{"name":"Captain","character_book":{"name":"Harbor","description":"Town","token_budget":512,"entries":[{"id":7,"keys":["port"],"secondary_keys":["night"],"enabled":false,"content":"Hi User","insertion_order":18,"extensions":{"position":4,"depth":3,"selectiveLogic":2,"probability":35,"case_sensitive":true,"outlet_name":"port","custom":{"large":987654321987654321987654321}}}]}}}`
	src, err := shelf.ImportUpload(ctx, "Captain.json", strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	id := src.Character.ID
	edit := card.Edits{Text: map[string]string{"character_book/entries/0/content": "Hi {{User}}"}}
	if err = shelf.SavePersonal(ctx, id, id, edit); err != nil {
		t.Fatal(err)
	}
	_, err = shelf.CopyWorldbook(ctx, id, "Harbor Atlas", "")
	var review *WorldbookReview
	if !errors.As(err, &review) || !reflect.DeepEqual(review.Fields, []string{"世界书.token_budget", "条目.extensions.custom"}) {
		t.Fatal(review, err)
	}
	items, err := shelf.ListResources(ctx, "worldbook")
	if err != nil || len(items) != 0 {
		t.Fatal("review created a book", err)
	}
	result, err := shelf.CopyWorldbook(ctx, id, "Harbor Atlas", review.Token)
	if err != nil || result.Duplicate {
		t.Fatal(result, err)
	}
	bookID := result.Resource.ID
	book, path, err := shelf.ResourceSourcePath(ctx, bookID)
	if err != nil {
		t.Fatal(err)
	}
	if book.Name != "Harbor Atlas" || book.Origins[id].Name != "Captain" || book.Worldbook.Entries[0].Enabled || !book.Worldbook.Entries[0].CaseSensitive {
		t.Fatal(book)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	share, err := shelf.Transfers.Create(ctx, "worldbook", bookID)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	shelf.Transfers.ServeHTTP(rec, httptest.NewRequest("GET", share.URL+"/source", nil))
	if rec.Code != 200 || share.SHA256 != book.SourceHash || !bytes.Equal(rec.Body.Bytes(), saved) {
		t.Fatal("transferred worldbook differs from managed copy")
	}
	var output struct {
		Entries      map[string]map[string]json.RawMessage
		OriginalData json.RawMessage
	}
	if err = json.Unmarshal(saved, &output); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"key": `["port"]`, "keysecondary": `["night"]`, "order": "18", "disable": "true", "position": "4", "depth": "3", "probability": "35", "selectiveLogic": "2", "outletName": `"port"`, "content": `"Hi {{User}}"`} {
		if got := string(output.Entries["7"][key]); got != want {
			t.Fatalf("%s=%s, want %s", key, got, want)
		}
	}
	if !bytes.Contains(output.OriginalData, []byte("987654321987654321987654321")) || !bytes.Contains(output.OriginalData, []byte("Hi {{User}}")) || bytes.Contains(saved, []byte("Captain.json")) {
		t.Fatal("snapshot lost fields or exported private attribution")
	}
	duplicate, err := shelf.CopyWorldbook(ctx, id, "Harbor Atlas", review.Token)
	if err != nil || !duplicate.Duplicate || duplicate.Resource.ID != bookID {
		t.Fatal(duplicate, err)
	}
	// The same book from another card adds a local origin to the existing copy.
	second, err := shelf.ImportUpload(ctx, "FirstMate.json", strings.NewReader(strings.Replace(raw, "Captain", "First Mate", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if err = shelf.SavePersonal(ctx, second.Character.ID, second.Character.ID, edit); err != nil {
		t.Fatal(err)
	}
	duplicate, err = shelf.CopyWorldbook(ctx, second.Character.ID, "Harbor Atlas", review.Token)
	if err != nil || !duplicate.Duplicate {
		t.Fatal(duplicate, err)
	}
	checkOrigins := func(a *App) {
		t.Helper()
		book, err := a.GetResource(ctx, bookID)
		if err != nil || len(book.Origins) != 2 || book.Origins[id].Filename != "Captain.json" {
			t.Fatal(book.Origins, err)
		}
	}
	checkOrigins(shelf)
	c, source, err := shelf.SourcePath(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	untouched, err := os.ReadFile(source)
	if err != nil || string(untouched) != raw {
		t.Fatal("source changed", err)
	}
	if err = shelf.SavePersonal(ctx, id, c.Personal.Hash, card.Edits{}); err != nil {
		t.Fatal(err)
	}
	if _, err = shelf.CopyWorldbook(ctx, id, "Harbor Atlas", review.Token); !errors.As(err, &review) {
		t.Fatal("stale confirmation accepted", err)
	}
	if err = shelf.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	stable, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stable, saved) {
		t.Fatal("copy followed source edit or delete", err)
	}
	var backup bytes.Buffer
	if _, err = shelf.WriteBackup(ctx, &backup); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	summary, err := restored.RestoreBackup(ctx, &backup)
	if err != nil || summary.Failed != 0 {
		t.Fatal(summary, err)
	}
	checkOrigins(restored)
	if err = restored.DeleteResource(ctx, bookID); err != nil {
		t.Fatal(err)
	}
	trash, err := restored.ListTrash()
	if err != nil || len(trash) != 1 {
		t.Fatal(trash, err)
	}
	if _, err = restored.RestoreTrash(ctx, trash[0].ID); err != nil {
		t.Fatal(err)
	}
	checkOrigins(restored)
}

func TestCopyWorldbookFailuresLeaveSourceAlone(t *testing.T) {
	ctx := context.Background()
	s, err := Open(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, raw := range []string{`{"name":"R","description":"ok"}`, `{"name":"R","character_book":{"entries":[{"id":1},{"id":1}]}}`} {
		result, err := s.ImportUpload(ctx, "R.json", strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.CopyWorldbook(ctx, result.Character.ID, "Book", ""); err == nil {
			t.Fatal("unexpected success")
		}
		_, path, err := s.SourcePath(ctx, result.Character.ID)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil || string(b) != raw {
			t.Fatal("source changed", err)
		}
	}
	rows, err := s.ListResources(ctx, "worldbook")
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
