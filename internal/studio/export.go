package studio

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	_ "image/jpeg"
	"image/png"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
)

type Artifact struct {
	Name, Filename string
	Raw            []byte
}

func (d Draft) Export(format string) (Artifact, error) {
	var a Artifact
	a.Name = strings.TrimSpace(d.Body.Name)
	if a.Name == "" {
		return a, errors.New("请先填写作品名称")
	}
	if len(d.Body.Openings) == 0 {
		return a, errors.New("请至少保留一个开场")
	}
	format, useCharacterName := strings.CutPrefix(format, "st-")
	if format == "" && !useCharacterName {
		format = "json"
		if d.HasCover {
			format = "png"
		}
	}
	if format != "png" && format != "json" {
		return a, errors.New("不支持的导出格式")
	}
	stem := strings.TrimRight(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, a.Name), " .")
	if len(stem) > 160 || stem == "" || !filepath.IsLocal(stem+"."+format) {
		stem = "character-card"
	}
	a.Filename = stem + "." + format
	s, err := parse(d.Base)
	if err != nil {
		return a, err
	}
	if useCharacterName {
		// Only the downloadable copy changes. The filename keeps the work title.
		d.Body.Name = d.Body.EffectiveCharacterName()
	}
	if err := s.apply(d.Body); err != nil {
		return a, err
	}
	raw, err := json.Marshal(s.root)
	if err != nil {
		return a, fmt.Errorf("encode card: %w", err)
	}
	if format == "png" {
		if len(d.Cover) < 20 {
			return a, errors.New("请先添加封面，或导出 JSON")
		}
		var out bytes.Buffer
		out.Write(d.Cover[:len(d.Cover)-12])
		if s.root["spec"] == "chara_card_v3" {
			writeChunk(&out, "ccv3", raw)
			// Readers of the V2 fallback only know name, not nickname.
			s.data["name"] = d.Body.EffectiveCharacterName()
			v2, err := json.Marshal(object{"spec": "chara_card_v2", "spec_version": "2.0", "data": s.data})
			if err != nil {
				return a, err
			}
			writeChunk(&out, "chara", v2)
		} else {
			writeChunk(&out, "chara", raw)
		}
		out.Write(d.Cover[len(d.Cover)-12:])
		raw = out.Bytes()
	}
	if int64(len(raw)) > card.MaxSourceSize {
		return a, errors.New("成品超过 64 MiB，请精简内容或更换较小的封面")
	}
	a.Raw = raw
	return a, nil
}

func (s source) setNames(title, character string) {
	s.set("name", title)
	if title != character {
		// Only promote a V2 remix when it needs the V3 nickname field.
		if s.root["spec"] == "chara_card_v2" {
			s.root["spec"], s.root["spec_version"] = "chara_card_v3", "3.0"
			if s.data["group_only_greetings"] == nil {
				s.data["group_only_greetings"] = []string{}
			}
		}
		s.set("nickname", character)
		return
	}
	if old, ok := s.data["nickname"].(string); ok {
		if s.root["nickname"] == old {
			delete(s.root, "nickname")
		}
		delete(s.data, "nickname")
	}
}

func (s source) set(key string, value any) {
	if old, ok := s.data[key].(string); ok && s.root[key] == old {
		s.root[key] = value
	}
	s.data[key] = value
}

func (s source) apply(m Manuscript) error {
	data := s.data
	s.setNames(strings.TrimSpace(m.Name), m.EffectiveCharacterName())
	s.set("creator", m.Creator)
	s.set("creator_notes", m.Notes)
	s.set("character_version", m.Version)
	s.set("tags", append([]string{}, m.Tags...))
	s.set("first_mes", m.Openings[0].Text)
	alt := make([]string, 0, len(m.Openings)-1)
	for _, op := range m.Openings[1:] {
		alt = append(alt, op.Text)
	}
	s.set("alternate_greetings", alt)
	entries := []object{}
	used := map[string]bool{}
	ids := map[string]bool{}
	for _, item := range s.entries {
		ids[fmt.Sprint(item["id"])] = true
	}
	nextID := 0
	for _, e := range m.Entries {
		var item object
		if e.Origin != "" {
			if used[e.Origin] {
				return ErrShape
			}
			used[e.Origin] = true
			index, err := strconv.Atoi(e.Origin)
			if err != nil {
				found := false
				for _, field := range fields {
					if field.key == e.Origin {
						found = true
						s.set(field.key, e.Text)
						break
					}
				}
				if !found {
					return ErrShape
				}
				continue
			}
			if index < 0 || index >= len(s.entries) || strconv.Itoa(index) != e.Origin {
				return ErrShape
			}
			item = s.entries[index]
			// Preserve separate original names and comments until the author renames the entry.
			title, _ := item["comment"].(string)
			if title == "" {
				title, _ = item["name"].(string)
			}
			if e.Title != title {
				item["comment"] = e.Title
				if _, ok := item["name"]; ok {
					item["name"] = e.Title
				}
			}
		} else {
			for ids[strconv.Itoa(nextID)] {
				nextID++
			}
			item = object{"comment": e.Title, "insertion_order": 100 + len(entries),
				"position": "before_char", "secondary_keys": []string{}, "selective": false, "use_regex": false, "extensions": object{}}
			if e.Rules != "" {
				dec := json.NewDecoder(strings.NewReader(e.Rules))
				dec.UseNumber()
				if !json.Valid([]byte(e.Rules)) || dec.Decode(&item) != nil || item == nil {
					return fmt.Errorf("「%s」的导入规则损坏，未导出", e.Title)
				}
				if old, ok := item["name"].(string); ok && item["comment"] == old {
					item["name"] = e.Title
				}
				item["comment"] = e.Title
			}
			item["id"] = nextID
			nextID++
		}
		if e.Enabled && !e.Constant && len(e.Keys) == 0 && e.Origin == "" && e.Rules == "" {
			return fmt.Errorf("请给「%s」填写关键词，或改为常驻", e.Title)
		}
		item["content"] = e.Text
		item["enabled"] = e.Enabled
		item["constant"] = e.Constant
		item["keys"] = append([]string{}, e.Keys...)
		entries = append(entries, item)
	}
	if _, ok := data["character_book"]; !ok {
		s.book["name"] = data["name"]
	}
	s.book["entries"] = entries
	data["character_book"] = s.book
	for _, style := range m.Styles {
		script, err := style.script()
		if err != nil {
			return fmt.Errorf("美化「%s」%w", style.Title, err)
		}
		s.scripts = append(s.scripts, script)
	}
	if len(s.scripts) > 0 {
		s.extensions["regex_scripts"] = s.scripts
	}
	data["extensions"] = s.extensions
	return nil
}

// Normalize uploaded images before use. No text chunks or metadata from the
// cover can override the authored payload in a reader.
func NormalizeCover(raw []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, errors.New("请选择有效的 PNG 或 JPEG 封面")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return nil, errors.New("封面不能超过 1600 万像素")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("封面图片不完整")
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode cover: %w", err)
	}
	if int64(out.Len()) > card.MaxSourceSize {
		return nil, errors.New("封面过大")
	}
	return out.Bytes(), nil
}

func writeChunk(out *bytes.Buffer, key string, raw []byte) {
	data := append([]byte("tEXt"+key), 0)
	data = base64.StdEncoding.AppendEncode(data, raw)
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data)-4)))
	out.Write(data)
	out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(data)))
}
