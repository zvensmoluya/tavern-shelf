package resource

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestWorldbookImportPreservesProjectionAndRespectsEdits(t *testing.T) {
	original := json.RawMessage(`{"name":"Harbor","token_budget":500,"entries":[{"id":5,"content":"one","keys":[],"enabled":false,"position":"after_char","extensions":{"position":4,"depth":3,"custom":98765432198765432198765}}]}`)
	raw, _, err := StandaloneWorldbook(original, "Test")
	if err != nil {
		t.Fatal(err)
	}
	got, warnings, err := EmbeddedWorldbook(raw)
	if err != nil || len(warnings) != 0 || !bytes.Equal(got, original) {
		t.Fatal(string(got), warnings, err)
	}
	changed := bytes.Replace(raw, []byte(`"content":"one"`), []byte(`"content":"edited"`), 1)
	got, warnings, err = EmbeddedWorldbook(changed)
	if err != nil || len(warnings) == 0 || !strings.Contains(string(got), "edited") || !strings.Contains(string(got), "98765432198765432198765") || bytes.Contains(got, []byte("originalData")) {
		t.Fatal(string(got), warnings, err)
	}
}

func TestWorldInfoImportBothShapes(t *testing.T) {
	for _, rows := range []string{
		`{"1":{"content":"second","displayIndex":1},"8":{"content":" first ","disable":true,"key":["a"],"keysecondary":["b"],"order":10,"position":4,"role":1,"depth":2,"probability":75,"caseSensitive":true,"custom_flag":123}}`,
		`[{"content":" first ","enabled":false,"keys":["a"],"secondary_keys":["b"],"insertion_order":10,"position":"before_char","case_sensitive":true,"extensions":{"position":4,"role":1,"depth":2,"probability":75},"custom_flag":123},{"content":"second"}]`,
	} {
		raw, warnings, err := EmbeddedWorldbook([]byte("\ufeff" + `{"entries":` + rows + "}"))
		if err != nil || len(warnings) != 1 {
			t.Fatal(err, warnings)
		}
		var book struct{ Entries []bookObject }
		if err = json.Unmarshal(raw, &book); err != nil || len(book.Entries) != 2 {
			t.Fatal(err, string(raw))
		}
		e := book.Entries[0]
		for key, want := range map[string]string{"content": `" first "`, "enabled": "false", "keys": `["a"]`, "secondary_keys": `["b"]`, "insertion_order": "10", "case_sensitive": "true", "custom_flag": "123"} {
			if string(e[key]) != want {
				t.Errorf("%s: %s", key, raw)
			}
		}
		var ext bookObject
		if json.Unmarshal(e["extensions"], &ext) != nil || string(ext["position"]) != "4" || string(ext["role"]) != "1" || string(ext["depth"]) != "2" || string(ext["probability"]) != "75" {
			t.Fatal(string(raw))
		}
	}
	for _, bad := range []string{`{}`, `{"entries":null}`, `{"entries":{"1":null}}`, `{"entries":[{"extensions":3}]}`, `{"entries":[{"position":false}]}`} {
		if _, _, err := EmbeddedWorldbook([]byte(bad)); err == nil {
			t.Fatalf("unsupported input %s", bad)
		}
	}
}
