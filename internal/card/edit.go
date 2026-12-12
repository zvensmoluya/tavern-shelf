package card

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Edits addresses fields in the immutable source, including original array indices.
type Edits struct {
	Text  map[string]string `json:"text,omitempty"`
	Added []string          `json:"added,omitempty"`
}

func (e Edits) Empty() bool { return len(e.Text) == 0 && len(e.Added) == 0 }

type EditField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Original string `json:"original"`
}

type editPayload struct {
	raw        json.RawMessage
	root       map[string]any
	fields     []EditField
	canAdd     bool
	start, end int
	keyword    string
}

type EditDocument struct {
	raw     []byte
	parts   []*editPayload
	primary *editPayload
}

func OpenEditor(raw []byte) (*EditDocument, error) {
	d := &EditDocument{raw: raw}
	if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		p, err := readEditPayload(raw)
		if err != nil {
			return nil, err
		}
		d.primary = p
		d.parts = []*editPayload{p}
		return d, nil
	}
	decodedSize := 0
	ended := false
	for pos := 8; pos < len(raw); {
		if len(raw)-pos < 12 {
			return nil, ErrInvalidPNG
		}
		size := uint64(binary.BigEndian.Uint32(raw[pos:]))
		if size > uint64(len(raw)-pos-12) {
			return nil, ErrInvalidPNG
		}
		end := pos + 8 + int(size)
		kind := string(raw[pos+4 : pos+8])
		data := raw[pos+8 : end]
		if crc32.ChecksumIEEE(raw[pos+4:end]) != binary.BigEndian.Uint32(raw[end:]) {
			return nil, ErrInvalidPNG
		}
		if kind == "tEXt" || kind == "zTXt" || kind == "iTXt" {
			key, payload := splitText(data)
			if strings.EqualFold(key, "ccv3") || strings.EqualFold(key, "chara") {
				if kind == "zTXt" {
					payload = inflateText(payload)
				} else if kind == "iTXt" {
					_, payload = splitInternationalText(data)
				}
				decoded, err := decodePayload(payload)
				if err != nil {
					return nil, err
				}
				decodedSize += len(decoded)
				if decodedSize > maxCardSize {
					return nil, errors.New("PNG 卡片数据超过可编辑大小限制")
				}
				p, err := readEditPayload(decoded)
				if err != nil {
					return nil, err
				}
				p.start, p.end, p.keyword = pos, end+4, key
				// Shelf reads the first ccv3, falling back to the first chara chunk.
				if d.primary == nil || (strings.EqualFold(key, "ccv3") && !strings.EqualFold(d.primary.keyword, "ccv3")) {
					d.primary = p
				}
				d.parts = append(d.parts, p)
			}
		}
		pos = end + 4
		if kind == "IEND" {
			ended = true
			break
		}
	}
	if !ended || d.primary == nil {
		return nil, ErrInvalidPNG
	}
	return d, nil
}

func readEditPayload(raw []byte) (*editPayload, error) {
	raw = bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xef, 0xbb, 0xbf})
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	value, ok := canonicalValue(dec, 0)
	root, isObject := value.(map[string]any)
	if _, err := dec.Token(); !ok || !isObject || err != io.EOF || !utf8.Valid(raw) {
		return nil, errors.New("这份卡片的数据不完整或字段有歧义，无法安全编辑")
	}
	data := root
	if nested, exists := root["data"]; exists && nested != nil {
		data, ok = nested.(map[string]any)
		if !ok {
			return nil, errors.New("无法编辑此卡片的数据结构")
		}
	}
	p := &editPayload{raw: raw, root: root, fields: []EditField{}}
	for _, field := range [][2]string{{"first_mes", "默认开场"}, {"description", "角色描述"}, {"personality", "性格"}, {"scenario", "场景"}, {"mes_example", "对话示例"}, {"system_prompt", "系统提示词"}, {"post_history_instructions", "历史后置指令"}, {"creator_notes", "作者说明"}, {"creatorcomment", "作者备注"}} {
		key := field[0]
		if s, ok := data[key].(string); ok || (key == "first_mes" && data[key] == nil) {
			p.fields = append(p.fields, EditField{key, field[1], s})
		}
	}
	for _, group := range [][2]string{{"alternate_greetings", "备用开场"}, {"group_only_greetings", "群聊开场"}} {
		list, ok := data[group[0]].([]any)
		if group[0] == "alternate_greetings" {
			p.canAdd = ok || data[group[0]] == nil
		}
		for i, item := range list {
			if s, ok := item.(string); ok {
				p.fields = append(p.fields, EditField{fmt.Sprintf("%s/%d", group[0], i), fmt.Sprintf("%s %d", group[1], i+1), s})
			}
		}
	}
	book, _ := data["character_book"].(map[string]any)
	entries, _ := book["entries"].([]any)
	for i, item := range entries {
		entry, _ := item.(map[string]any)
		if s, ok := entry["content"].(string); ok {
			name, _ := entry["name"].(string)
			comment, _ := entry["comment"].(string)
			label := fmt.Sprintf("世界书 · %d", i+1)
			if title := firstNonEmpty(name, comment); title != "" {
				label += " · " + title
			}
			p.fields = append(p.fields, EditField{fmt.Sprintf("character_book/entries/%d/content", i), label, s})
		}
	}
	return p, nil
}

func (d *EditDocument) Fields() []EditField { return d.primary.fields }
func (d *EditDocument) CanAdd() bool        { return d.primary.canAdd }

// Payload returns the authoritative JSON for an independent working copy.
func (d *EditDocument) Payload() []byte { return bytes.Clone(d.primary.raw) }

// EmbeddedWorldbook returns the original JSON object from the same payload
// selected by the card reader, rather than its lossy display projection.
func (d *EditDocument) EmbeddedWorldbook() (json.RawMessage, error) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
		Book json.RawMessage `json:"character_book"`
	}
	if err := json.Unmarshal(d.primary.raw, &envelope); err != nil {
		return nil, err
	}
	if _, nested := d.primary.root["data"].(map[string]any); nested {
		var data struct {
			Book json.RawMessage `json:"character_book"`
		}
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return nil, err
		}
		envelope.Book = data.Book
	}
	if len(envelope.Book) == 0 || envelope.Book[0] != '{' {
		return nil, errors.New("这张角色卡没有可另存的内嵌世界书")
	}
	return envelope.Book, nil
}

// Only decode containers on edited paths. Opaque values (including extension
// strings and large numbers) retain their JSON representation.
type textPatch struct {
	children map[string]*textPatch
	value    *string
	added    []string
}

func (p *textPatch) child(key string) *textPatch {
	if p.children == nil {
		p.children = make(map[string]*textPatch)
	}
	if p.children[key] == nil {
		p.children[key] = &textPatch{}
	}
	return p.children[key]
}

func (p *textPatch) apply(raw json.RawMessage) (json.RawMessage, error) {
	if p.value != nil {
		return json.Marshal(*p.value)
	}
	if len(p.added) > 0 || (len(raw) > 0 && raw[0] == '[') {
		var list []json.RawMessage
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, err
			}
		}
		for key, child := range p.children {
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(list) {
				return nil, errors.New("无效的卡片条目位置")
			}
			list[i], err = child.apply(list[i])
			if err != nil {
				return nil, err
			}
		}
		for _, s := range p.added {
			v, err := json.Marshal(s)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		return json.Marshal(list)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	for key, child := range p.children {
		value, err := child.apply(obj[key])
		if err != nil {
			return nil, err
		}
		obj[key] = value
	}
	return json.Marshal(obj)
}

// Render preserves non-card PNG chunks byte for byte. Alternate embedded card
// payloads keep their own extension data and must agree on each touched field.
func (d *EditDocument) Render(edits Edits) ([]byte, error) {
	if edits.Empty() {
		return d.raw, nil
	}
	originals := map[string]string{}
	for _, field := range d.Fields() {
		originals[field.Key] = field.Original
	}
	var out bytes.Buffer
	last := 0
	for _, p := range d.parts {
		patch := &textPatch{}
		target := patch
		if _, nested := p.root["data"].(map[string]any); nested {
			target = patch.child("data")
		}
		matched := 0
		for _, f := range p.fields {
			if v, ok := edits.Text[f.Key]; ok {
				if orig, exists := originals[f.Key]; !exists || orig != f.Original {
					return nil, errors.New("PNG 内嵌版本在此字段上不一致，无法同步修改")
				}
				leaf := target
				for _, key := range strings.Split(f.Key, "/") {
					leaf = leaf.child(key)
				}
				leaf.value = &v
				// Some enveloped cards also carry matching legacy text at the top level.
				if target != patch && !strings.Contains(f.Key, "/") {
					if legacy, ok := p.root[f.Key].(string); ok && legacy == f.Original {
						patch.child(f.Key).value = &v
					}
				}
				matched++
			}
		}
		if matched != len(edits.Text) {
			return nil, errors.New("修改引用了此卡片版本中不存在的字段")
		}
		if len(edits.Added) > 0 {
			if !p.canAdd {
				return nil, errors.New("卡内备用开场的格式不支持添加")
			}
			for _, s := range edits.Added {
				if strings.TrimSpace(s) == "" {
					return nil, errors.New("新增的备用开场不能为空")
				}
			}
			target.child("alternate_greetings").added = edits.Added
		}
		encoded, err := patch.apply(p.raw)
		if err != nil {
			return nil, err
		}
		if p.keyword == "" {
			if len(encoded) > maxCardSize {
				return nil, errors.New("修订后的卡片超过大小限制")
			}
			return encoded, nil
		}
		chunk := append([]byte("tEXt"), []byte(p.keyword)...)
		chunk = append(chunk, 0)
		chunk = base64.StdEncoding.AppendEncode(chunk, encoded)
		out.Write(d.raw[last:p.start])
		out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(chunk)-4)))
		out.Write(chunk)
		out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk)))
		last = p.end
		if out.Len() > maxCardSize {
			return nil, errors.New("修订后的卡片超过大小限制")
		}
	}
	out.Write(d.raw[last:])
	if out.Len() > maxCardSize {
		return nil, errors.New("修订后的卡片超过大小限制")
	}
	return out.Bytes(), nil
}
