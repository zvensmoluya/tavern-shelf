package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
)

func TestPersonalRevisionLifecycle(t *testing.T) {
	ctx := context.Background()
	options := Options{DataDir: t.TempDir(), TransferBindHost: "127.0.0.1"}
	shelf, err := Open(options)
	if err != nil {
		t.Fatal(err)
	}
	original := `{"name":"Rin","creator":"C","first_mes":"User and {{User}}","extensions":{"plugin":{"code":"<script>opaque</script>","id":99999999999999999999}}}`
	collect := func(raw string) string {
		t.Helper()
		r, err := shelf.ImportUpload(ctx, "Rin.json", strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return r.Character.ID
	}
	id := collect(original)
	sibling := collect(strings.Replace(original, "User and", "Author and", 1))
	edits := card.Edits{Text: map[string]string{"first_mes": "{{User}} and {{User}}"}, Added: []string{"Good morning!"}}
	editor, err := shelf.Editor(ctx, id)
	if err != nil || !editor.CanAdd {
		t.Fatal(editor, err)
	}
	if err = shelf.SavePersonal(ctx, id, editor.Revision, edits); err != nil {
		t.Fatal(err)
	}
	if err = shelf.SavePersonal(ctx, id, editor.Revision, card.Edits{}); !errors.Is(err, ErrEditConflict) {
		t.Fatalf("stale reset: %v", err)
	}
	if err = shelf.Close(); err != nil {
		t.Fatal(err)
	}
	shelf, err = Open(options)
	if err != nil {
		t.Fatal(err)
	}
	defer shelf.Close()
	verify := func(a *App) {
		t.Helper()
		c, err := a.Get(ctx, id)
		if err != nil || c.PersonalManifest == nil || c.PersonalManifest.Greetings.FirstMessage != edits.Text["first_mes"] || c.PersonalManifest.Greetings.AlternateCount != 1 {
			t.Fatalf("missing revision: %v", err)
		}
		if c.Manifest.Greetings.FirstMessage != "User and {{User}}" {
			t.Fatal("source manifest changed")
		}
		other, err := a.Get(ctx, sibling)
		if err != nil || other.Personal != nil || other.GroupID != c.GroupID {
			t.Fatal("edited associated card", err)
		}
		_, path, err := a.SourcePath(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != original {
			t.Fatal("original changed", err)
		}
	}
	verify(shelf)
	editor, err = shelf.Editor(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = shelf.SavePersonal(ctx, id, editor.Revision, card.Edits{Text: map[string]string{"extensions": "bad"}}); err == nil {
		t.Fatal("accepted invalid edit")
	}
	verify(shelf)
	share, err := shelf.Transfers.Create(ctx, "character", id)
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	shelf.Transfers.ServeHTTP(recorder, httptest.NewRequest("GET", share.URL+"/source", nil))
	data, err := io.ReadAll(recorder.Result().Body)
	if err != nil || recorder.Code != 200 || share.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) || share.Size != int64(len(data)) || !bytes.Contains(data, []byte("Good morning!")) || !bytes.Contains(data, []byte("99999999999999999999")) {
		t.Fatalf("invalid transfer: %s", data)
	}
	var backup bytes.Buffer
	if _, err = shelf.WriteBackup(ctx, &backup); err != nil {
		t.Fatal(err)
	}
	dest, err := Open(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()
	summary, err := dest.RestoreBackup(ctx, &backup)
	if err != nil || summary.Failed != 0 {
		t.Fatal(summary, err)
	}
	verify(dest)
	if err = shelf.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	trash, err := shelf.ListTrash()
	if err != nil || len(trash) != 1 {
		t.Fatal(trash, err)
	}
	if _, err = shelf.RestoreTrash(ctx, trash[0].ID); err != nil {
		t.Fatal(err)
	}
	verify(shelf)
	if err = shelf.SavePersonal(ctx, id, editor.Revision, card.Edits{}); err != nil {
		t.Fatal(err)
	}
	c, path, err := shelf.PlayablePath(ctx, id)
	if err != nil || c.Personal != nil || c.SourceHash != id {
		t.Fatal("reset failed", err)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != original {
		t.Fatal("wrong transfer after reset", err)
	}
}
