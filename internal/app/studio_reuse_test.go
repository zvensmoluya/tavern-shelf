package app

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

func TestStudioReuseIsIndependent(t *testing.T) {
	ctx := t.Context()
	a, err := Open(Options{DataDir: t.TempDir(), TransferBindHost: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	src := `{"spec":"chara_card_v3","spec_version":"3.0","data":{"name":"Sol","creator":"Nova","description":"a pilot","first_mes":"published","character_book":{"entries":[{"id":4,"comment":"Rain","constant":true,"enabled":true,"content":"Storm","extensions":{"position":4,"depth":3,"custom":12345678901234567890}}]}}}`
	result, err := a.ImportUpload(ctx, "sol.json", strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	c := result.Character
	if err = a.SavePersonal(ctx, c.ID, c.SourceHash, card.Edits{Text: map[string]string{"first_mes": "personal"}}); err != nil {
		t.Fatal(err)
	}
	for _, original := range []bool{true, false} {
		m, err := a.Material(ctx, "character", c.ID, original)
		if err != nil || m.Personal == original || (m.Openings[0].Text == "published") != original {
			t.Fatal(m, err)
		}
	}
	author, err := a.NewDraft(ctx, DraftRequest{CharacterID: c.ID, Original: true})
	if err != nil || author.Body.Remix.Personal || author.Body.Openings[0].Text != "published" {
		t.Fatal(author, err)
	}
	d, err := a.NewDraft(ctx, DraftRequest{CharacterID: c.ID})
	if err != nil || !d.Body.Remix.Personal || d.Body.Openings[0].Text != "personal" {
		t.Fatal(d, err)
	}
	if _, err = a.DraftWorldbook(ctx, d.ID, 2, "A", []int{0}, ""); !errors.Is(err, store.ErrDraftConflict) {
		t.Fatal(err)
	}
	if _, err = a.DraftWorldbook(ctx, d.ID, 1, "A", []int{0, 0}, ""); err == nil {
		t.Fatal("accepted duplicate index")
	}
	var review *WorldbookReview
	if _, err = a.DraftWorldbook(ctx, d.ID, 1, "A", []int{1, 0}, ""); !errors.As(err, &review) {
		t.Fatal(err)
	}
	if items, err := a.ListResources(ctx, "worldbook"); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
	book, err := a.DraftWorldbook(ctx, d.ID, 1, "A", []int{1, 0}, review.Token)
	if err != nil {
		t.Fatal(err)
	}
	dup, err := a.DraftWorldbook(ctx, d.ID, 1, "A", []int{0, 1}, review.Token)
	if err != nil || !dup.Duplicate {
		t.Fatal(err, dup)
	}
	imported, err := a.Material(ctx, "worldbook", book.Resource.ID, false)
	if err != nil || len(imported.Entries) != 2 || imported.Entries[0].Text != "a pilot" || imported.Entries[1].Text != "Storm" || len(imported.Openings) != 0 {
		t.Fatal(imported, err)
	}
	draftCopy, err := a.Material(ctx, "draft", d.ID, false)
	if err != nil || len(draftCopy.Openings) != 1 || draftCopy.Entries[0].Origin != "" || draftCopy.Entries[1].Origin != "" {
		t.Fatal(draftCopy, err)
	}
	target, err := a.NewDraft(ctx, DraftRequest{})
	if err != nil {
		t.Fatal(err)
	}
	target.Body.Name = "Coast"
	target.Body.Entries = imported.Entries
	target.Body.Openings = draftCopy.Openings
	if _, err = a.Store.SaveDraft(ctx, target.ID, 1, target.Body); err != nil {
		t.Fatal(err)
	}
	if err = a.Store.DeleteDraft(ctx, d.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err = a.Delete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err = a.DeleteResource(ctx, book.Resource.ID); err != nil {
		t.Fatal(err)
	}
	artifact, err := a.DraftArtifact(ctx, target.ID, 2, "json")
	if err != nil || !bytes.Contains(artifact.Raw, []byte("12345678901234567890")) || !bytes.Contains(artifact.Raw, []byte("personal")) {
		t.Fatal(err, string(artifact.Raw))
	}
	reopened, err := a.Store.Draft(ctx, author.ID, false)
	if err != nil || reopened.Body.Remix.Creator != "Nova" || reopened.Body.Remix.Name != "Sol" {
		t.Fatal(reopened, err)
	}
}

func TestMaterialRejectsDamagedSource(t *testing.T) {
	ctx := t.Context()
	a, err := Open(Options{DataDir: t.TempDir(), TransferBindHost: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r, err := a.ImportUpload(ctx, "world.json", strings.NewReader(`{"entries":{"1":{"content":"old"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	_, file, err := a.ResourceSourcePath(ctx, r.Resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	damaged := `{"entries":{"1":{"content":"bad"}}}`
	if err = os.WriteFile(file, []byte(damaged), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Material(ctx, "worldbook", r.Resource.ID, false); err == nil {
		t.Fatal("accepted mismatched source")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != damaged {
		t.Fatal("changed managed file", err)
	}
	if list, err := a.Store.Drafts(ctx); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err = a.NewDraft(ctx, DraftRequest{Parts: &studio.Parts{}}); err == nil {
		t.Fatal("accepted missing remix source")
	}
}
