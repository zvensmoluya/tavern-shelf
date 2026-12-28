package store

import (
	"path/filepath"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

func TestLegacyDraftNames(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "drafts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	for _, tc := range []struct {
		base []byte
		want string
	}{
		{nil, "Rain"},
		{[]byte(`{"spec":"chara_card_v3","data":{"name":"Original","nickname":"Ada"}}`), "Ada"},
	} {
		d, err := s.CreateDraft(ctx, studio.Blank(), tc.base, nil)
		if err != nil {
			t.Fatal(err)
		}
		old := []byte(`{"name":"Rain","entries":[],"openings":[{"text":"{{char}}"}],"styles":[],"tags":[]}`)
		if _, err = s.db.Exec("UPDATE studio_drafts SET name='Rain', manuscript=? WHERE id=?", old, d.ID); err != nil {
			t.Fatal(err)
		}
		for _, assets := range []bool{false, true} {
			d, err = s.Draft(ctx, d.ID, assets)
			if err != nil || d.Revision != 1 || d.Body.CharacterName != tc.want || d.Body.Name != "Rain" {
				t.Fatal(d, err)
			}
		}
		d.Body.CharacterName = ""
		d.Body.Name = "Cloud"
		if _, err = s.SaveDraft(ctx, d.ID, d.Revision, d.Body); err != nil {
			t.Fatal(err)
		}
		got, err := s.Draft(ctx, d.ID, true)
		if err != nil || got.Body.CharacterName != "" || got.Body.EffectiveCharacterName() != "Cloud" {
			t.Fatal(got, err)
		}
	}
}
