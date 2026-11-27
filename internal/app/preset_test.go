package app

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
)

func TestExistingPresetRebuildsOnDetailRead(t *testing.T) {
	ctx := context.Background()
	shelf, err := Open(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer shelf.Close()
	raw := []byte("\xef\xbb\xbf" + `{"prompts":[{"identifier":"main","content":" keep \n"}],"prompt_order":[]}`)
	imported, err := shelf.ImportUpload(ctx, "Original name.json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	item := imported.Resource
	db, err := sql.Open("sqlite", shelf.Paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy := `{"preset":{"type":"openai","fieldCount":2,"promptCount":1,"fields":[],"textBlocks":[]}}`
	if _, err := db.Exec("UPDATE resources SET details_json=? WHERE id=?", legacy, item.ID); err != nil {
		t.Fatal(err)
	}
	list, err := shelf.ListResources(ctx, "preset")
	if err != nil || len(list) != 1 || list[0].Preset != nil {
		t.Fatalf("expected lightweight list: %#v %v", list, err)
	}

	path := filepath.Join(shelf.Paths.Library, item.SourceRelPath)
	wrong := []byte(`{"prompts":[],"prompt_order":[]}`)
	if err := os.WriteFile(path, wrong, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := shelf.GetResource(ctx, item.ID); err == nil {
		t.Fatal("mismatched source accepted")
	}
	var stored string
	if err := db.QueryRow("SELECT details_json FROM resources WHERE id=?", item.ID).Scan(&stored); err != nil || stored != legacy {
		t.Fatalf("failed rebuild changed metadata: %q %v", stored, err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, wrong) {
		t.Fatalf("failed rebuild changed file: %q %v", data, err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}

	detail, err := shelf.GetResource(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Preset.SchemaVersion != manifest.PresetSchemaVersion || detail.Preset.Prompts[0].Content != " keep \n" || detail.Name != "Original name" || !detail.ImportedAt.Equal(item.ImportedAt) || detail.SourceHash != item.SourceHash {
		t.Fatalf("rebuilt detail mismatch: %#v", detail)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("rebuild changed file: %q %v", data, err)
	}
	cached, err := shelf.Store.GetResource(ctx, item.ID)
	if err != nil || cached.Preset.SchemaVersion != manifest.PresetSchemaVersion {
		t.Fatalf("new projection not cached: %#v %v", cached, err)
	}
}
