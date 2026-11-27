package resource

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
)

func TestPresetPromptDefinitionsAndOrders(t *testing.T) {
	raw := `{"prompts":[{"name":"Rules","identifier":"main","content":"  {{user}}\n","role":"system","injection_depth":0},{"identifier":"chatHistory","marker":true},{"identifier":"spare","content":"<script>manual</script>"},null],"prompt_order":[{"character_id":100000,"order":[{"identifier":"chatHistory","enabled":true},{"identifier":"main","enabled":false},{"identifier":"missing"}]},{"character_id":"alt","order":[{"identifier":"main","enabled":"maybe"}]}]}`
	parsed, err := ParseJSON([]byte(raw), "Preset")
	if err != nil {
		t.Fatal(err)
	}
	p := parsed.Preset
	if len(p.Prompts) != 4 || p.Prompts[0].Content != "  {{user}}\n" || !p.Prompts[1].Marker || p.Prompts[2].Identifier != "spare" || p.Prompts[3].Fields[0].Value != "null" {
		t.Fatalf("prompt definitions lost: %#v", p.Prompts)
	}
	if p.Prompts[0].Fields[0].Value != "0" || len(p.Orders) != 2 || p.Orders[0].CharacterID != "100000" || p.Orders[1].CharacterID != "alt" {
		t.Fatalf("metadata mismatch: %#v", p)
	}
	refs := p.Orders[0].Entries
	if len(refs) != 3 || refs[0].Identifier != "chatHistory" || refs[0].Enabled == nil || !*refs[0].Enabled || refs[1].Enabled == nil || *refs[1].Enabled || refs[2].Enabled != nil || p.Orders[1].Entries[0].Enabled != nil {
		t.Fatalf("order or tri-state flags lost: %#v", refs)
	}
	if p.Sections[0].Fields[0].Key != "prompt_order" {
		t.Fatal("malformed order should also be available as source data")
	}
}

func TestPresetFieldsBySubtype(t *testing.T) {
	for _, tt := range []struct{ source, section, key, want string }{
		{`{"name":"SYS","content":" {{user}}\n","post_history":""}`, "templates", "content", " {{user}}\n"},
		{`{"name":"SYS","content":"hi","post_history":""}`, "templates", "post_history", ""},
		{`{"name":"Think","prefix":"<think>","suffix":"</think>","separator":" \r\n"}`, "templates", "separator", " \r\n"},
		{`{"input_sequence":" User: ","output_sequence":"  "}`, "templates", "output_sequence", "  "},
		{`{"story_string":"{{description}}","example_separator":"\n"}`, "templates", "example_separator", "\n"},
		{`{"samplers":["top_k","temperature"],"sampler_priority":[]}`, "samplers", "samplers", "[\n  \"top_k\",\n  \"temperature\"\n]"},
		{`{"phrase_rep_pen":"medium","order":[2,1],"temperature":1,"prefix":"vanilla"}`, "model", "prefix", "vanilla"},
		{`{"sampler_order":[6,0],"rep_pen":1,"temp":0.8}`, "samplers", "sampler_order", "[\n  6,\n  0\n]"},
		{`{"prompts":[],"prompt_order":[],"new_chat_prompt":" [start] "}`, "messages", "new_chat_prompt", " [start] "},
		{`{"prompts":[],"prompt_order":[],"unknown":9007199254740993}`, "other", "unknown", "9007199254740993"},
	} {
		parsed, err := ParseJSON([]byte(tt.source), "Preset")
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(parsed.Preset.Sections, func(s manifest.PresetSection) bool { return s.Key == tt.section })
		if i < 0 {
			t.Fatalf("%s missing section %s", tt.source, tt.section)
		}
		fields := parsed.Preset.Sections[i].Fields
		j := slices.IndexFunc(fields, func(f manifest.PresetField) bool { return f.Key == tt.key })
		if j < 0 || fields[j].Value != tt.want {
			t.Fatalf("%s: unexpected fields %#v", tt.source, fields)
		}
	}
}

func TestPresetExtensionScriptsAreReadableData(t *testing.T) {
	raw := `{"prompts":[],"prompt_order":[],"extensions":{"regex_scripts":[{"scriptName":"Format","findRegex":"(.*)","replaceString":" <b>$1</b> ","disabled":false}],"future":{"x":9007199254740993}}}`
	parsed, err := ParseJSON([]byte(raw), "Example")
	if err != nil {
		t.Fatal(err)
	}
	fields := parsed.Preset.Sections[0].Fields
	if len(fields) != 2 || !json.Valid([]byte(fields[0].Value)) || fields[1].Entries[0].Name != "Format" || fields[1].Entries[0].Fields[2].Value != " <b>$1</b> " {
		t.Fatalf("extension fields: %#v", fields)
	}
}
