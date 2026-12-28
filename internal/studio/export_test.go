package studio

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
)

func TestIndependentCardAndCharacterNames(t *testing.T) {
	d := Draft{Body: Blank()}
	d.Body.CharacterName = " 林夏 "
	if _, err := d.Export("json"); err == nil {
		t.Fatal("character name alone should not silently set the work title")
	}
	d.Body.Name = " 雨夜 "
	d.Body.Entries[0].Text = "{{char}}值夜班。"
	d.Body.Openings[0].Text = "{{char}}推开门。"
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	d.Cover = cover.Bytes()
	for _, format := range []string{"json", "png", "st-json", "st-png"} {
		t.Run(format, func(t *testing.T) {
			out, err := d.Export(format)
			if err != nil || out.Name != "雨夜" || out.Filename != "雨夜."+strings.TrimPrefix(format, "st-") {
				t.Fatal(out.Filename, err)
			}
			doc, err := card.OpenEditor(out.Raw)
			if err != nil {
				t.Fatal(err)
			}
			m, err := FromCard(doc.Payload())
			if err != nil || m.CharacterName != "林夏" || m.Entries[0].Text != d.Body.Entries[0].Text || m.Openings[0].Text != d.Body.Openings[0].Text {
				t.Fatal(m, err)
			}
			title := "雨夜"
			if strings.HasPrefix(format, "st-") {
				title = "林夏"
			}
			if m.Name != title {
				t.Fatal(m.Name)
			}
			if strings.HasSuffix(format, "png") {
				_, chunk, ok := bytes.Cut(out.Raw, []byte("tEXtchara\x00"))
				if !ok || len(chunk) <= 16 {
					t.Fatal("missing V2 fallback")
				}
				raw, err := base64.StdEncoding.DecodeString(string(chunk[:len(chunk)-16]))
				if err != nil || !bytes.Contains(raw, []byte(`"name":"林夏"`)) {
					t.Fatal(string(raw), err)
				}
			}
		})
	}
	d.Body.Name = "新标题"
	material, err := d.Material()
	if err != nil || material.Name != "新标题" || material.CharacterName != "林夏" {
		t.Fatal(material, err)
	}
}

func TestRemixCharacterName(t *testing.T) {
	base := []byte(`{"spec":"chara_card_v3","data":{"name":"Rain","nickname":"Ada","first_mes":"{{char}}"}}`)
	for _, parts := range []Parts{FullCard(), {Openings: true}} {
		m, b, err := Remix(base, "id", false, parts)
		if err != nil || m.Name != "Rain" || m.CharacterName != "Ada" {
			t.Fatal(m, err)
		}
		m.CharacterName = "  "
		out, err := (Draft{Body: m, Base: b}).Export("json")
		if err != nil || bytes.Contains(out.Raw, []byte("nickname")) {
			t.Fatal(string(out.Raw), err)
		}
	}
	m, b, err := Remix([]byte(sourceCard), "id", false, FullCard())
	if err != nil || m.CharacterName != "Ada" {
		t.Fatal(m, err)
	}
	m.Name = "Island"
	out, err := (Draft{Body: m, Base: b}).Export("json")
	if err != nil || !bytes.Contains(out.Raw, []byte("chara_card_v3")) || !bytes.Contains(out.Raw, []byte("opaque-helper")) {
		t.Fatal(string(out.Raw), err)
	}
	mat, err := CardMaterial(out.Raw)
	if err != nil || mat.Name != "Island" || mat.CharacterName != "Ada" {
		t.Fatal(mat, err)
	}
}

func TestWriteCardAndReplaceCoverPayload(t *testing.T) {
	d := Draft{Body: Blank()}
	d.Body.Name = "雨夜书店"
	d.Body.Entries[0].Text = "{{char}}在书店工作。"
	d.Body.Entries = append(d.Body.Entries, Entry{Title: "秘密", Enabled: false, Keys: []string{"钥匙"}, Text: "内室", Folder: "仅草稿分组"})
	d.Body.Openings = []Opening{{"草稿标题", "{{char}}推开门。"}, {"再见", "下次见"}}
	d.Body.Styles = []Style{{Kind: "panel", Title: "状态", Tag: "status", Enabled: true, Example: "草稿示例"}}
	file, err := d.Export("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"仅草稿分组", "草稿标题", "草稿示例"} {
		if bytes.Contains(file.Raw, []byte(word)) {
			t.Fatalf("private draft content %s leaked", word)
		}
	}
	c, err := card.ParseJSON(bytes.NewReader(file.Raw))
	if err != nil {
		t.Fatal(err)
	}
	m := c.Manifest
	if m.Character.Name != d.Body.Name || m.Greetings.FirstMessage != d.Body.Openings[0].Text || m.Greetings.Alternate[0] != "下次见" || m.CharacterBook.EntryCount != 2 {
		t.Fatalf("unexpected card: %+v", m)
	}
	a, b := m.CharacterBook.Entries[0], m.CharacterBook.Entries[1]
	if a.Content != d.Body.Entries[0].Text || !a.Constant || !a.Enabled || b.Enabled || b.Constant || b.Keys[0] != "钥匙" || a.InsertionOrder >= b.InsertionOrder {
		t.Fatal(a, b)
	}
	r := m.RegexScripts[0]
	if !r.MarkdownOnly || r.PromptOnly || r.Disabled || !reflect.DeepEqual(r.Placement, []int{2}) || r.FindRegex != `/<status>([\s\S]*?)<\/status>/g` || !strings.Contains(r.ReplaceString, "$1") {
		t.Fatal(r)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	d.Cover = buf.Bytes()
	old, err := d.Export("png")
	if err != nil {
		t.Fatal(err)
	}
	d.Cover, err = NormalizeCover(old.Raw)
	if err != nil {
		t.Fatal(err)
	}
	d.Body.Name = "改名"
	out, err := d.Export("png")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := card.ParsePNG(bytes.NewReader(out.Raw))
	if err != nil || parsed.Name != "改名" || bytes.Count(out.Raw, []byte("tEXtccv3")) != 1 || bytes.Count(out.Raw, []byte("tEXtchara")) != 1 {
		t.Fatal(parsed.Name, err)
	}
	if parsed.Manifest.Greetings.FirstMessage != "{{char}}推开门。" || parsed.Manifest.CharacterBook.Entries[0].Content != "{{char}}在书店工作。" {
		t.Fatal("renaming the character should preserve placeholders")
	}
	doc, err := card.OpenEditor(out.Raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Render(card.Edits{Text: map[string]string{"first_mes": "test"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCopyPreservesOriginalSettingsAndOpaqueExtensions(t *testing.T) {
	base := []byte(`{"spec":"chara_card_v2","spec_version":"2.0","data":{"name":"Old","description":"A","first_mes":"start","character_book":{"extensions":{"future":1},"entries":[{"id":1,"comment":"A","content":"one","enabled":false,"extensions":{"depth":4},"insertion_order":707},{"id":0,"comment":"B","content":"two","keys":["a,b"]}]},"extensions":{"unknown":{"huge":9007199254740993},"regex_scripts":[{"scriptName":"retained","findRegex":"test","something":"opaque"}]}}}`)
	body, err := FromCard(base)
	if err != nil {
		t.Fatal(err)
	}
	body.Entries[0].Text = "updated"
	body.Entries[1], body.Entries[2] = body.Entries[2], body.Entries[1]
	body.Entries = append(body.Entries, Entry{Title: "another", Constant: true, Enabled: true})
	d := Draft{Body: body, Base: base}
	file, err := d.Export("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`"huge":9007199254740993`, `"depth":4`, `"insertion_order":707`, `"something":"opaque"`, `"description":"updated"`, `"id":2`, `"keys":["a,b"]`} {
		if !bytes.Contains(file.Raw, []byte(needle)) {
			t.Fatal(needle, string(file.Raw))
		}
	}
	if bytes.Contains(base, []byte("updated")) {
		t.Fatal("base changed")
	}
}

func TestFailedOutputDoesNotPreventDrafting(t *testing.T) {
	d := Draft{Body: Blank()}
	if _, err := d.Export("json"); err == nil {
		t.Fatal("missing name accepted")
	}
	d.Body.Name = "../test"
	if _, err := d.Export("png"); err == nil {
		t.Fatal("missing cover accepted")
	}
	if _, err := NormalizeCover([]byte("not a picture")); err == nil {
		t.Fatal("bad cover accepted")
	}
	d.Body.Styles = []Style{{Kind: "fold", Tag: "</script>"}}
	if _, err := d.Export("json"); err == nil {
		t.Fatal("bad tag accepted")
	}
	d.Body.Styles = []Style{{Kind: "badge", Tag: "心情"}}
	file, err := d.Export("json")
	if err != nil || strings.ContainsAny(file.Filename, `\/`) {
		t.Fatal(file.Filename, err)
	}
	if _, err := FromCard([]byte(`{"spec":"chara_card_v3","data":{"name":"X","character_book":{"entries":{}}}}`)); err == nil {
		t.Fatal("invalid entries discarded")
	}
}
