package resource

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

// EmbeddedWorldbook projects standalone World Info into a single card book.
// A Shelf export's originalData is authoritative only while its projection
// still matches the editable standalone entries.
func EmbeddedWorldbook(raw []byte) (json.RawMessage, []string, error) {
	raw = bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xef, 0xbb, 0xbf})
	var book bookObject
	if json.Unmarshal(raw, &book) != nil || len(book["entries"]) == 0 {
		return nil, nil, ErrUnsupported
	}
	order, ok := decodeWorldbookEntries(book["entries"])
	if !ok {
		return nil, nil, ErrUnsupported
	}
	var rows map[string]bookObject
	if bytes.HasPrefix(bytes.TrimSpace(book["entries"]), []byte("[")) {
		// Some tools serialize native rows as a list rather than a keyed map.
		var items []bookObject
		if err := json.Unmarshal(book["entries"], &items); err != nil {
			return nil, nil, err
		}
		rows = make(map[string]bookObject, len(items))
		for i, row := range items {
			rows[strconv.Itoa(i)] = row
		}
	} else if json.Unmarshal(book["entries"], &rows) != nil {
		return nil, nil, ErrUnsupported
	}
	warnings := []string{}
	if original := book["originalData"]; len(original) > 0 {
		if sameProjection(original, rows) {
			return original, warnings, nil
		}
		warnings = append(warnings, "独立条目与内嵌备份不同，按独立条目导入")
	}
	delete(book, "originalData")
	entries := make([]bookObject, 0, len(order))
	unknown := map[string]bool{}
	for _, item := range order {
		row := rows[item.key]
		if row == nil {
			return nil, nil, errors.New("世界书包含无效条目")
		}
		e, err := cardEntry(row, item.entry, unknown)
		if err != nil {
			return nil, nil, fmt.Errorf("世界书条目 %s: %w", item.key, err)
		}
		entries = append(entries, e)
	}
	for key := range unknown {
		warnings = append(warnings, "未识别的条目字段 "+key+" 将按原值保留，效果取决于播放器")
	}
	sort.Strings(warnings)
	converted, err := json.Marshal(entries)
	if err != nil {
		return nil, nil, err
	}
	book["entries"] = converted
	result, err := json.Marshal(book)
	return result, warnings, err
}

func sameProjection(original json.RawMessage, rows map[string]bookObject) bool {
	projection, _, err := StandaloneWorldbook(original, "")
	if err != nil {
		return false
	}
	var envelope struct {
		Entries map[string]bookObject `json:"entries"`
	}
	if json.Unmarshal(projection, &envelope) != nil {
		return false
	}
	a, err := json.Marshal(envelope.Entries)
	if err != nil {
		return false
	}
	b, err := json.Marshal(rows)
	return err == nil && bytes.Equal(a, b)
}

var cardExtensions = func() map[string]string {
	fields := make(map[string]string, len(worldInfoExtensions))
	for cardKey, standaloneKey := range worldInfoExtensions {
		fields[standaloneKey] = cardKey
	}
	return fields
}()

func cardEntry(row bookObject, entry worldInfoEntry, unknown map[string]bool) (bookObject, error) {
	e := bookObject{}
	ext := bookObject{}
	if v := row["extensions"]; len(v) > 0 && string(v) != "null" {
		if json.Unmarshal(v, &ext) != nil || ext == nil {
			return nil, errors.New("扩展字段格式异常")
		}
	}
	for key, value := range row {
		switch key {
		case "id", "uid", "extensions", "disable", "enabled", "position", "key", "keys", "keysecondary", "secondary_keys", "order", "insertion_order", "caseSensitive":
			continue
		case "comment", "name", "content", "constant", "selective", "use_regex", "case_sensitive":
			e[key] = value
		default:
			if target, known := cardExtensions[key]; known {
				ext[target] = value
			} else {
				unknown[key] = true
				e[key] = value
			}
		}
	}
	enabled := !entry.Disable
	if entry.Enabled != nil {
		enabled = *entry.Enabled
	}
	e["enabled"] = json.RawMessage(strconv.FormatBool(enabled))
	e["keys"], _ = json.Marshal(append(append([]string{}, entry.Key...), entry.Keys...))
	e["secondary_keys"], _ = json.Marshal(append(append([]string{}, entry.KeySecondary...), entry.SecondaryKeys...))
	if value := row["insertion_order"]; value != nil {
		e["insertion_order"] = value
	} else if value := row["order"]; value != nil {
		e["insertion_order"] = value
	}
	if v := row["caseSensitive"]; v != nil && string(v) != "null" {
		e["case_sensitive"] = v
		ext["case_sensitive"] = v
	}
	if v := row["position"]; v != nil {
		switch string(v) {
		case `"before_char"`, `"after_char"`:
			e["position"] = v
		default:
			var position int
			if json.Unmarshal(v, &position) != nil || string(v) == "null" {
				return nil, errors.New("插入位置格式异常")
			}
			ext["position"] = v
			if position == 0 {
				e["position"] = json.RawMessage(`"before_char"`)
			} else {
				e["position"] = json.RawMessage(`"after_char"`)
			}
		}
	}
	encoded, err := json.Marshal(ext)
	e["extensions"] = encoded
	return e, err
}
