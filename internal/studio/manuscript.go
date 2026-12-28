package studio

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Summary struct {
	ID       string    `json:"id"`
	Revision int64     `json:"revision"`
	Updated  time.Time `json:"updated"`
	Name     string    `json:"name"`
	HasCover bool      `json:"hasCover"`
	Copied   bool      `json:"copied"`
}

type Draft struct {
	Summary
	Body Manuscript `json:"body"`
	// Opaque source data never passes through JavaScript numbers or the editable form.
	Base  []byte `json:"-"`
	Cover []byte `json:"-"`
}

type Manuscript struct {
	Remix         *Attribution `json:"remix,omitempty"`
	Name          string       `json:"name"` // Work title, used for listings and filenames.
	CharacterName string       `json:"characterName"`
	Creator       string       `json:"creator"`
	Version       string       `json:"version"`
	Notes         string       `json:"notes"`
	Tags          []string     `json:"tags"`
	Entries       []Entry      `json:"entries"`
	Openings      []Opening    `json:"openings"`
	Styles        []Style      `json:"styles"`
}

func (m Manuscript) EffectiveCharacterName() string {
	if name := strings.TrimSpace(m.CharacterName); name != "" {
		return name
	}
	return strings.TrimSpace(m.Name)
}

type Entry struct {
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Folder   string   `json:"folder"`
	Enabled  bool     `json:"enabled"`
	Constant bool     `json:"constant"`
	Keys     []string `json:"keys"`
	// Empty for new entries, index for original book entries, field name for built-in text.
	Origin string `json:"origin"`
	// Imported rule data travels as opaque JSON text, never as JS numbers.
	Rules string `json:"rules,omitempty"`
}

type Opening struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Style struct {
	Title       string `json:"title"`
	Enabled     bool   `json:"enabled"`
	Kind        string `json:"kind"`
	Tag         string `json:"tag"`
	Example     string `json:"example"`
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
}

func Blank() Manuscript {
	return Manuscript{
		Tags:     []string{},
		Entries:  []Entry{{Title: "人物设定", Enabled: true, Constant: true, Keys: []string{}}},
		Openings: []Opening{{Title: "初遇"}},
		Styles:   []Style{},
	}
}

var fields = []struct{ key, title string }{
	{"description", "角色描述"}, {"personality", "性格"}, {"scenario", "场景"}, {"mes_example", "对话示例"},
	{"system_prompt", "系统提示词"}, {"post_history_instructions", "历史后置指令"},
}

var ErrShape = errors.New("这张卡的字段格式无法安全复制，原卡未改动")

type object = map[string]any

// Read only the shape that the studio edits. Everything else belongs to the base.
type source struct {
	root, data, book, extensions object
	entries                      []object
	scripts                      []any
}

func parse(base []byte) (source, error) {
	var s source
	if len(base) == 0 {
		s.root = object{"spec": "chara_card_v3", "spec_version": "3.0", "data": object{
			"description": "", "personality": "", "scenario": "", "mes_example": "", "system_prompt": "",
			"post_history_instructions": "", "group_only_greetings": []string{}, "assets": []any{},
		}}
	} else {
		dec := json.NewDecoder(bytes.NewReader(base))
		dec.UseNumber()
		if err := dec.Decode(&s.root); err != nil {
			return s, ErrShape
		}
	}
	var ok bool
	if s.data, ok = s.root["data"].(object); !ok || (s.root["spec"] != "chara_card_v2" && s.root["spec"] != "chara_card_v3") {
		return s, errors.New("目前只能复制标准 V2 / V3 角色卡")
	}
	s.extensions = object{}
	if v := s.data["extensions"]; v != nil {
		if s.extensions, ok = v.(object); !ok {
			return s, ErrShape
		}
	}
	if v := s.extensions["regex_scripts"]; v != nil {
		if s.scripts, ok = v.([]any); !ok {
			return s, ErrShape
		}
	}
	s.book = object{"extensions": object{}}
	if v := s.data["character_book"]; v != nil {
		if s.book, ok = v.(object); !ok {
			return s, ErrShape
		}
		if raw := s.book["entries"]; raw != nil {
			list, ok := raw.([]any)
			if !ok {
				return s, ErrShape
			}
			for _, item := range list {
				entry, ok := item.(object)
				if !ok {
					return s, ErrShape
				}
				s.entries = append(s.entries, entry)
			}
		}
	}
	return s, nil
}

func FromCard(base []byte) (Manuscript, error) {
	s, err := parse(base)
	if err != nil {
		return Manuscript{}, err
	}
	return s.manuscript()
}

func (s source) manuscript() (Manuscript, error) {
	m := Blank()
	var err error
	// Refuse ambiguous types instead of overwriting them with form defaults.
	str := func(v any) string {
		if v == nil {
			return ""
		}
		t, ok := v.(string)
		if !ok {
			err = ErrShape
		}
		return t
	}
	list := func(v any) []string {
		result := []string{}
		if v != nil {
			values, ok := v.([]any)
			if !ok {
				err = ErrShape
			}
			for _, x := range values {
				result = append(result, str(x))
			}
		}
		return result
	}
	flag := func(v any, def bool) bool {
		if v == nil {
			return def
		}
		b, ok := v.(bool)
		if !ok {
			err = ErrShape
		}
		return b
	}
	m.Name = str(s.data["name"])
	m.CharacterName = str(s.data["nickname"])
	m.CharacterName = m.EffectiveCharacterName()
	m.Version = str(s.data["character_version"])
	m.Creator = str(s.data["creator"])
	m.Notes = str(s.data["creator_notes"])
	m.Tags = list(s.data["tags"])
	m.Openings[0] = Opening{Text: str(s.data["first_mes"])}
	for _, text := range list(s.data["alternate_greetings"]) {
		m.Openings = append(m.Openings, Opening{Text: text})
	}
	m.Entries = []Entry{}
	for _, field := range fields {
		if text := str(s.data[field.key]); text != "" {
			m.Entries = append(m.Entries, Entry{Title: field.title, Text: text, Enabled: true, Constant: true, Origin: field.key, Keys: []string{}})
		}
	}
	for i, item := range s.entries {
		title := str(item["comment"])
		if title == "" {
			title = str(item["name"])
		}
		m.Entries = append(m.Entries, Entry{Title: title, Text: str(item["content"]), Enabled: flag(item["enabled"], true),
			Constant: flag(item["constant"], false), Keys: list(item["keys"]), Origin: strconv.Itoa(i)})
	}
	return m, err
}

var tagName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_-]{0,47}$`)

func (style Style) script() (object, error) {
	pattern, replacement := style.Pattern, style.Replacement
	if style.Kind == "custom" {
		if strings.TrimSpace(pattern) == "" {
			return nil, errors.New("请填写自定义匹配表达式")
		}
	} else {
		if !tagName.MatchString(style.Tag) {
			return nil, errors.New("标签须以文字或下划线开头，最多 48 个文字、数字、下划线或连字符")
		}
		pattern = `/<` + style.Tag + `>([\s\S]*?)<\/` + style.Tag + `>/g`
		switch style.Kind {
		case "badge":
			replacement = `<span style="background:#28453e;color:#c6f2db;border-radius:1em;padding:0.15em 0.7em">$1</span>`
		case "panel":
			replacement = `<div style="border-left:3px solid #86b8a3;padding:0.5em 1em;background:rgba(125,175,155,.12);white-space:pre-wrap">$1</div>`
		case "fold":
			replacement = `<details><summary>` + style.Tag + `</summary><div style="white-space:pre-wrap">$1</div></details>`
		default:
			return nil, errors.New("未知的美化样式")
		}
	}
	return object{"scriptName": style.Title, "findRegex": pattern, "replaceString": replacement, "placement": []int{2},
		"markdownOnly": true, "promptOnly": false, "disabled": !style.Enabled, "runOnEdit": true, "trimStrings": []string{}, "substituteRegex": 0}, nil
}
