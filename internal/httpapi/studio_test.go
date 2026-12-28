package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/app"
	"github.com/zvensmoluya/tavern-shelf/internal/card"
	"github.com/zvensmoluya/tavern-shelf/internal/studio"
	"github.com/zvensmoluya/tavern-shelf/internal/transfer"
)

func TestStudioLifecycle(t *testing.T) {
	root := t.TempDir()
	var shelf *app.App
	var handler http.Handler
	start := func() {
		var err error
		shelf, err = app.Open(app.Options{DataDir: root, TransferBindHost: "127.0.0.1"})
		if err != nil {
			t.Fatal(err)
		}
		handler, err = Handler(shelf)
		if err != nil {
			t.Fatal(err)
		}
	}
	start()
	defer func() { _ = shelf.Close() }()
	call := func(method, path string, data any, status int, out any) []byte {
		t.Helper()
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return w.Body.Bytes()
	}
	const api = "/api/drafts"
	var d studio.Draft
	call("POST", api, struct{}{}, 201, &d)
	if d.ID == "" || d.HasCover || d.Copied || d.Revision != 1 {
		t.Fatal(d)
	}
	path := api + "/" + d.ID
	call("GET", path+"/export?revision=1", nil, 422, nil)
	d.Body.Name = "试写"
	d.Body.CharacterName = "林夏"
	d.Body.Entries[0].Text = "开门"
	d.Body.Openings[0].Text = "欢迎"
	call("PUT", path+"?revision=1", d.Body, 200, &d.Summary)
	call("PUT", path+"?revision=1", studio.Blank(), 409, nil)
	call("DELETE", path+"?revision=1", nil, 409, nil)
	call("PUT", path+"/cover?revision=2", "invalid", 422, nil)
	if err := shelf.Close(); err != nil {
		t.Fatal(err)
	}
	start()
	var saved studio.Draft
	call("GET", path, nil, 200, &saved)
	if saved.Revision != 2 || saved.Body.Entries[0].Text != "开门" || saved.Body.CharacterName != "林夏" || saved.Name != "试写" {
		t.Fatal(saved)
	}
	exported := call("GET", path+"/export?revision=2&format=json", nil, 200, nil)
	compatible := call("GET", path+"/export?revision=2&format=st-json", nil, 200, nil)
	if !bytes.Contains(compatible, []byte(`"name":"林夏"`)) || bytes.Contains(compatible, []byte(`"nickname"`)) {
		t.Fatal(string(compatible))
	}
	var session transfer.Session
	call("POST", path+"/transfer?revision=2", nil, 201, &session)
	if session.Kind != "character" || session.SHA256 != fmt.Sprintf("%x", sha256.Sum256(exported)) {
		t.Fatal(session)
	}
	d.Body.Name = "第二版"
	call("PUT", path+"?revision=2", d.Body, 200, nil)
	resp, err := http.Get(session.URL + "/source")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || !bytes.Equal(got, exported) {
		t.Fatal("preview changed after edit", err)
	}
	call("DELETE", "/api/transfers/"+session.ID, nil, 204, nil)
	chars, err := shelf.List(t.Context())
	if err != nil || len(chars) != 0 {
		t.Fatal("preview entered library", err)
	}
	var result struct {
		ID        string
		Duplicate bool
	}
	call("POST", path+"/collect?revision=2", nil, 409, nil)
	call("POST", path+"/collect?revision=3", nil, 200, &result)
	if result.ID == "" || result.Duplicate {
		t.Fatal(result)
	}
	call("POST", path+"/collect?revision=3", nil, 200, &result)
	if !result.Duplicate {
		t.Fatal("duplicate not recognized")
	}
	c, original, err := shelf.SourcePath(t.Context(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := shelf.SavePersonal(t.Context(), c.ID, c.SourceHash, card.Edits{Text: map[string]string{"first_mes": "个人开场"}}); err != nil {
		t.Fatal(err)
	}
	var copy studio.Draft
	call("POST", api, map[string]string{"characterId": c.ID}, 201, &copy)
	if !copy.Copied || copy.Body.Openings[0].Text != "个人开场" || copy.ID == d.ID || copy.Name != "第二版" || copy.Body.CharacterName != "林夏" {
		t.Fatal(copy)
	}
	call("DELETE", path+"?revision=3", nil, 204, nil)
	raw, err := os.ReadFile(original)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != c.SourceHash {
		t.Fatal("original changed", err)
	}
	if err := shelf.Delete(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", api+"/"+copy.ID+"/export?revision=1", nil, 200, nil)
	copyPath := api + "/" + copy.ID
	var cover bytes.Buffer
	if err := jpeg.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("PUT", copyPath+"/cover?revision=1", &cover)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	call("PUT", copyPath+"/cover?revision=2", "broken", 422, nil)
	call("DELETE", copyPath+"/cover?revision=1", nil, 409, nil)
	if !bytes.HasPrefix(call("GET", copyPath+"/cover", nil, 200, nil), []byte("\x89PNG")) {
		t.Fatal("invalid cover")
	}
	out := call("GET", copyPath+"/export?revision=2&format=png", nil, 200, nil)
	parsed, err := card.ParsePNG(bytes.NewReader(out))
	if err != nil || parsed.Manifest.Greetings.FirstMessage != "个人开场" {
		t.Fatal("cover update changed card", err)
	}
	call("DELETE", copyPath+"/cover?revision=2", nil, 200, nil)
	call("GET", copyPath+"/cover", nil, 404, nil)
	call("GET", copyPath+"/export?revision=3&format=png", nil, 422, nil)
}
