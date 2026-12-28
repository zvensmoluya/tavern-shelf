package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type Attribution struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Creator  string `json:"creator"`
	Personal bool   `json:"personal"`
	Parts    Parts  `json:"parts"`
}

type Parts struct {
	Profile    bool `json:"profile"`
	Cover      bool `json:"cover"`
	Fields     bool `json:"fields"`
	Book       bool `json:"book"`
	Openings   bool `json:"openings"`
	Regex      bool `json:"regex"`
	Extensions bool `json:"extensions"`
}

func FullCard() Parts {
	return Parts{Profile: true, Cover: true, Fields: true, Book: true, Openings: true, Regex: true, Extensions: true}
}

// Remix builds a private base. Without extensions we start with a fresh V3
// envelope so opaque scripts cannot survive in mirrored or unknown fields.
func Remix(base []byte, sourceID string, personal bool, parts Parts) (Manuscript, []byte, error) {
	s, err := parse(base)
	if err != nil {
		return Manuscript{}, nil, err
	}
	m, err := s.manuscript()
	if err != nil {
		return Manuscript{}, nil, err
	}
	m.Remix = &Attribution{ID: sourceID, Name: m.Name, Creator: m.Creator, Personal: personal, Parts: parts}
	if parts == FullCard() {
		return m, base, nil
	}
	if !parts.Profile {
		m.Creator, m.Notes, m.Version, m.Tags = "", "", "", []string{}
		for _, k := range []string{"creator", "creator_notes", "character_version", "tags", "creator_notes_multilingual", "character_notes", "creator_notes_html"} {
			delete(s.data, k)
			delete(s.root, k)
		}
	}
	if !parts.Openings {
		m.Openings = Blank().Openings
		for _, k := range []string{"first_mes", "alternate_greetings", "group_only_greetings"} {
			delete(s.root, k)
			delete(s.data, k)
		}
		s.data["group_only_greetings"] = []string{}
	}
	if !parts.Fields {
		for _, f := range fields {
			s.data[f.key] = ""
			delete(s.root, f.key)
		}
	}
	if !parts.Book {
		delete(s.root, "character_book")
		delete(s.data, "character_book")
	}
	m.Entries = slices.DeleteFunc(m.Entries, func(e Entry) bool {
		_, err := strconv.Atoi(e.Origin)
		if err == nil {
			return !parts.Book
		}
		return !parts.Fields
	})
	if !parts.Extensions {
		fresh, err := parse(nil)
		if err != nil {
			return Manuscript{}, nil, err
		}
		if parts.Regex && len(s.scripts) > 0 {
			fresh.data["extensions"] = object{"regex_scripts": s.scripts}
		}
		s = fresh
		for i := range m.Entries {
			e := &m.Entries[i]
			if _, err := strconv.Atoi(e.Origin); err == nil {
				e.Origin = ""
				// In text-only mode no hidden trigger can activate a keyless entry.
				if !e.Constant && len(e.Keys) == 0 {
					e.Enabled = false
				}
			}
		}
	} else {
		if !parts.Regex {
			delete(s.extensions, "regex_scripts")
			delete(s.root, "regex_scripts")
			if ext, ok := s.root["extensions"].(object); ok {
				delete(ext, "regex_scripts")
			}
		}
		if !parts.Cover {
			for _, container := range []object{s.root, s.data} {
				delete(container, "avatar")
				if assets, ok := container["assets"].([]any); ok {
					container["assets"] = slices.DeleteFunc(assets, func(v any) bool {
						asset, _ := v.(object)
						return asset["type"] == "icon"
					})
				}
			}
		}
	}
	raw, err := json.Marshal(s.root)
	return m, raw, err
}

type Material struct {
	Name          string    `json:"name"`
	CharacterName string    `json:"characterName"`
	Creator       string    `json:"creator"`
	Personal      bool      `json:"personal"`
	Entries       []Entry   `json:"entries"`
	Openings      []Opening `json:"openings"`
	Warnings      []string  `json:"warnings"`
}

// Detach entries from the source indexes. A fixed field becomes a regular
// always-on setting, never a write to the destination card's fixed fields.
func (d Draft) Material() (Material, error) {
	s, err := parse(d.Base)
	if err != nil {
		return Material{}, err
	}
	return s.material(d.Body)
}

func (s source) material(m Manuscript) (Material, error) {
	out := Material{Name: m.Name, CharacterName: m.EffectiveCharacterName(), Creator: m.Creator,
		Entries: slices.Clone(m.Entries), Openings: slices.Clone(m.Openings), Warnings: []string{}}
	for i := range out.Entries {
		e := &out.Entries[i]
		e.Keys = append([]string{}, e.Keys...)
		if index, err := strconv.Atoi(e.Origin); err == nil {
			if index < 0 || index >= len(s.entries) {
				return Material{}, ErrShape
			}
			rule := maps.Clone(s.entries[index])
			for _, key := range []string{"id", "content", "keys", "constant", "enabled"} {
				delete(rule, key)
			}
			if _, ok := rule["comment"]; !ok {
				rule["comment"] = e.Title
			}
			raw, err := json.Marshal(rule)
			if err != nil {
				return Material{}, err
			}
			e.Rules = string(raw)
		}
		e.Origin = ""
	}
	for key := range s.book {
		if key == "entries" || key == "name" || key == "description" {
			continue
		}
		if ext, ok := s.book[key].(object); key == "extensions" && ok && len(ext) == 0 {
			continue
		}
		out.Warnings = append(out.Warnings, "不继承整本书的 "+key)
	}
	slices.Sort(out.Warnings)
	return out, nil
}

func CardMaterial(base []byte) (Material, error) {
	s, err := parse(base)
	if err != nil {
		return Material{}, err
	}
	m, err := s.manuscript()
	if err != nil {
		return Material{}, err
	}
	return s.material(m)
}

func BookMaterial(book json.RawMessage) (Material, error) {
	base, err := json.Marshal(object{"spec": "chara_card_v3", "data": object{"character_book": book}})
	if err != nil {
		return Material{}, err
	}
	material, err := CardMaterial(base)
	material.Openings = []Opening{}
	return material, err
}

// SelectedBook exports only selected settings in document order, independent
// of incomplete greetings, styles or fields in the rest of the draft.
func (d Draft) SelectedBook(name string, indexes []int) (json.RawMessage, error) {
	if len(indexes) == 0 {
		return nil, errors.New("请至少选择一条设定")
	}
	selected := make(map[int]bool, len(indexes))
	for _, i := range indexes {
		if i < 0 || i >= len(d.Body.Entries) || selected[i] {
			return nil, errors.New("选择的设定已变化，请重新选择")
		}
		selected[i] = true
	}
	s, err := parse(d.Base)
	if err != nil {
		return nil, err
	}
	m := Blank()
	m.Name = strings.TrimSpace(name)
	m.Entries = nil
	for i, e := range d.Body.Entries {
		if !selected[i] {
			continue
		}
		if _, err := strconv.Atoi(e.Origin); err != nil {
			e.Origin = ""
		}
		m.Entries = append(m.Entries, e)
	}
	if err := s.apply(m); err != nil {
		return nil, fmt.Errorf("另存设定失败: %w", err)
	}
	return json.Marshal(object{"name": m.Name, "entries": s.book["entries"]})
}
