package studio

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

const sourceCard = `{
 "spec":"chara_card_v2", "spec_version":"2.0", "first_mes":"greeting", "unknown":"root-extra",
 "data":{
  "name":"Ada", "creator":"Alice", "creator_notes":"notes", "tags":["coast"],
  "description":"{{char}} is a painter", "scenario":"port", "first_mes":"greeting",
  "alternate_greetings":["another"], "group_only_greetings":["group-greeting"],
  "assets":[{"type":"icon","uri":"portrait"}],
  "extensions":{"regex_scripts":[{"scriptName":"old-regex"}],"helper":"opaque-helper"},
  "character_book":{"name":"Island","token_budget":800,"entries":[
   {"id":0,"comment":"Pier","keys":["tide"],"content":"  off shore\n","enabled":false,"constant":false,"insertion_order":5,
    "extensions":{"depth":3,"position":4,"big":987654321987654321987654321}},
   {"id":1,"comment":"Fog","keys":[],"content":"<state>mist</state>","enabled":true,"constant":true}
  ]}
 }
}`

func TestRemixInheritance(t *testing.T) {
	full := FullCard()
	body, base, err := Remix([]byte(sourceCard), "source", true, full)
	if err != nil || string(base) != sourceCard || !body.Remix.Personal || body.Remix.ID != "source" || body.Remix.Creator != "Alice" {
		t.Fatal(body, err)
	}
	cases := []struct {
		name            string
		parts           Parts
		present, absent []string
	}{
		{"full", full, []string{"root-extra", "old-regex", "opaque-helper", "987654321987654321987654321", "another"}, []string{`"remix"`}},
		{"text", Parts{Fields: true, Book: true, Openings: true, Profile: true}, []string{"chara_card_v3", "painter", "mist", "another", "Alice", "Pier"}, []string{"root-extra", "old-regex", "opaque-helper", "portrait", "987654321987654321987654321", "token_budget"}},
		{"partial", Parts{Extensions: true, Fields: true}, []string{"painter", "opaque-helper", "root-extra"}, []string{"Alice", "coast", "old-regex", "portrait", "Pier", "group-greeting", `"greeting"`, "another"}},
		{"regex only", Parts{Regex: true}, []string{"old-regex", "Ada"}, []string{"painter", "root-extra", "opaque-helper", "Alice", "mist", "another"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, b, err := Remix([]byte(sourceCard), "source", false, tc.parts)
			if err != nil || m.Remix.Creator != "Alice" || m.Remix.Personal || len(m.Openings) < 1 || m.Entries == nil {
				t.Fatal(m, err)
			}
			out, err := (Draft{Base: b, Body: m}).Export("json")
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range tc.present {
				if !bytes.Contains(out.Raw, []byte(s)) {
					t.Errorf("missing %q: %s", s, out.Raw)
				}
			}
			for _, s := range tc.absent {
				if bytes.Contains(out.Raw, []byte(s)) {
					t.Errorf("unexpected %q: %s", s, out.Raw)
				}
			}
		})
	}
}

func TestDetachAndReuseEntries(t *testing.T) {
	m, err := CardMaterial([]byte(sourceCard))
	if err != nil || len(m.Entries) != 4 || len(m.Openings) != 2 || len(m.Warnings) != 1 {
		t.Fatal(m, err)
	}
	if m.Entries[0].Origin != "" || !m.Entries[0].Constant || m.Entries[2].Enabled || m.Entries[2].Text != "  off shore\n" {
		t.Fatal(m.Entries)
	}
	d := Draft{Body: Blank()}
	d.Body.Name = "New"
	d.Body.Entries = append(d.Body.Entries, m.Entries[2], m.Entries[0], m.Entries[2])
	d.Body.Entries[1].Title = "Renamed"
	d.Body.Entries[1].Text = "New text"
	d.Body.Entries[1].Enabled = true
	raw, err := json.Marshal(d.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &d.Body); err != nil {
		t.Fatal(err)
	}
	artifact, err := d.Export("json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parse(artifact.Raw)
	if err != nil || len(s.entries) != 4 || s.data["description"] != "" || s.entries[1]["comment"] != "Renamed" || s.entries[1]["content"] != "New text" || s.entries[1]["enabled"] != true || s.entries[3]["enabled"] != false {
		t.Fatal(string(artifact.Raw), err)
	}
	for i, item := range s.entries {
		if item["id"].(json.Number).String() != strconv.Itoa(i) {
			t.Fatal(s.entries)
		}
	}
	if strings.Count(string(artifact.Raw), "987654321987654321987654321") != 2 || bytes.Contains(artifact.Raw, []byte("old-regex")) {
		t.Fatal(string(artifact.Raw))
	}
	for _, bad := range [][]int{nil, {-1}, {0, 0}, {4}} {
		if _, err = d.SelectedBook("test", bad); err == nil {
			t.Errorf("accepted invalid selection %v", bad)
		}
	}
	d.Body.Entries[1].Rules = "not JSON"
	if _, err = d.Export("json"); err == nil {
		t.Fatal("corrupt rules were ignored")
	}
	if _, err = d.SelectedBook("test", []int{2}); err != nil {
		t.Fatal(err)
	}
}
