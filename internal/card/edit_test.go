package card

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestEditPNGPreservesCoverExtensionsAndBothPayloads(t *testing.T) {
	raw := makePNGCard(t, pngTextChunk{"tEXt", []byte("Comment\x00keep me")}, pngTextChunk{"tEXt", append([]byte("chara\x00"), []byte(v2Card)...)}, pngTextChunk{"iTXt", append([]byte("ccv3\x00\x00\x00\x00\x00"), []byte(v2Card)...)})
	d, err := OpenEditor(raw)
	if err != nil {
		t.Fatal(err)
	}
	edits := Edits{Text: map[string]string{"character_book/entries/1/content": "{{User}} arrived."}, Added: []string{"A new beginning."}}
	edited, err := d.Render(edits)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := ParsePNG(bytes.NewReader(raw))
	after, err := ParsePNG(bytes.NewReader(edited))
	if err != nil || before.CoverHash == "" || before.CoverHash != after.CoverHash || after.Manifest.Greetings.AlternateCount != 3 || !bytes.Contains(edited, []byte("Comment\x00keep me")) {
		t.Fatalf("invalid edited PNG: %v", err)
	}
	result, err := OpenEditor(edited)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.parts) != 2 {
		t.Fatal("lost embedded card")
	}
	var expected map[string]any
	if err := json.Unmarshal([]byte(v2Card), &expected); err != nil {
		t.Fatal(err)
	}
	data := expected["data"].(map[string]any)
	list := data["alternate_greetings"].([]any)
	data["alternate_greetings"] = append(list, "A new beginning.")
	data["character_book"].(map[string]any)["entries"].([]any)[1].(map[string]any)["content"] = "{{User}} arrived."
	encoded, _ := json.Marshal(expected)
	for _, p := range result.parts {
		got, _ := json.Marshal(p.root)
		if !bytes.Equal(got, encoded) {
			t.Fatal("untouched payload data changed")
		}
	}
}

func TestExtractEmbeddedBookUsesPreferredPNGData(t *testing.T) {
	raw := makePNGCard(t,
		pngTextChunk{"tEXt", []byte("chara\x00" + `{"data":{"character_book":{"entries":[]}}}`)},
		pngTextChunk{"tEXt", []byte("ccv3\x00" + v2Card)})
	doc, err := OpenEditor(raw)
	if err != nil {
		t.Fatal(err)
	}
	book, err := doc.EmbeddedWorldbook()
	if err != nil || !bytes.Contains(book, []byte("The sealed gate")) {
		t.Fatalf("wrong embedded worldbook: %s, %v", book, err)
	}
}

func TestEditRefusesAmbiguityAndPreservesUnexpectedFields(t *testing.T) {
	if _, err := OpenEditor([]byte(`{"name":"A","name":"B"}`)); err == nil {
		t.Fatal("accepted duplicate keys")
	}
	raw := []byte(`{"name":"A","alternate_greetings":"unexpected","first_mes":"User","unknown":987654321987654321987654321}`)
	d, err := OpenEditor(raw)
	if err != nil {
		t.Fatal(err)
	}
	if d.CanAdd() {
		t.Fatal("offered to overwrite malformed alternate greetings")
	}
	if _, err = d.Render(Edits{Added: []string{"new"}}); err == nil {
		t.Fatal("replaced malformed field")
	}
	if _, err = d.Render(Edits{Text: map[string]string{"extensions": "overwrite"}}); err == nil {
		t.Fatal("accepted unknown edit")
	}
	output, err := d.Render(Edits{Text: map[string]string{"first_mes": "{{User}}"}})
	if err != nil || !bytes.Contains(output, []byte("987654321987654321987654321")) {
		t.Fatal("lost numeric precision", err)
	}
	if bytes.Equal(raw, output) {
		t.Fatal("edit missing")
	}
}
