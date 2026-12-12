package resource

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/zvensmoluya/tavern-shelf/internal/library"
	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
)

var ErrUnsupported = errors.New("unsupported Shelf resource format")

const maxResourceSize = 64 << 20

type Parsed struct {
	Kind        string
	Subtype     string
	Name        string
	Description string
	Worldbook   *manifest.CharacterBook
	Preset      *manifest.Preset
}

type worldbookEnvelope struct {
	Entries     json.RawMessage `json:"entries"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
}

type worldInfoEntry struct {
	UID                    int      `json:"uid"`
	Key                    []string `json:"key"`
	Keys                   []string `json:"keys"`
	KeySecondary           []string `json:"keysecondary"`
	SecondaryKeys          []string `json:"secondary_keys"`
	Comment                string   `json:"comment"`
	Name                   string   `json:"name"`
	Content                string   `json:"content"`
	Constant               bool     `json:"constant"`
	Selective              bool     `json:"selective"`
	UseRegex               bool     `json:"use_regex"`
	CaseSensitive          bool     `json:"case_sensitive"`
	WorldInfoCaseSensitive *bool    `json:"caseSensitive"`
	Order                  int      `json:"order"`
	InsertionOrder         int      `json:"insertion_order"`
	Disable                bool     `json:"disable"`
	Enabled                *bool    `json:"enabled"`
	DisplayIndex           int      `json:"displayIndex"`
}

type indexedEntry struct {
	key   string
	entry worldInfoEntry
}

// ReadManaged reads only the managed source identified by the stored hash.
func ReadManaged(root, relativePath, hash string) ([]byte, error) {
	file, err := os.OpenInRoot(root, relativePath)
	if err != nil {
		return nil, fmt.Errorf("open managed resource: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxResourceSize {
		return nil, fmt.Errorf("invalid managed resource %q", relativePath)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxResourceSize+1))
	if err != nil {
		return nil, fmt.Errorf("read managed resource: %w", err)
	}
	digest := sha256.Sum256(raw)
	if len(raw) > maxResourceSize || hex.EncodeToString(digest[:]) != hash {
		return nil, fmt.Errorf("managed resource does not match its recorded source hash")
	}
	return raw, nil
}

func ParseFile(path string) (Parsed, error) {
	if strings.ToLower(filepath.Ext(path)) != ".json" {
		return Parsed{}, ErrUnsupported
	}
	file, err := os.Open(path)
	if err != nil {
		return Parsed{}, fmt.Errorf("open resource: %w", err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxResourceSize))
	if err != nil {
		return Parsed{}, fmt.Errorf("read resource JSON: %w", err)
	}
	return ParseJSON(raw, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

func ParseJSON(raw []byte, fallbackName string) (Parsed, error) {
	// Tolerate a UTF-8 BOM just as character parsing does. Only the parsing
	// view changes; the importer hashes and stores the original source bytes.
	raw = bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xef, 0xbb, 0xbf})
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return Parsed{}, fmt.Errorf("decode resource JSON: %w", err)
	}
	var spec string
	if json.Unmarshal(object["spec"], &spec) == nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(spec)), "chara_card_") {
		return Parsed{}, ErrUnsupported
	}
	if parsed, ok := parseWorldbook(raw, fallbackName); ok {
		return parsed, nil
	}
	if parsed, ok := parsePreset(object, fallbackName); ok {
		return parsed, nil
	}
	return Parsed{}, ErrUnsupported
}

func parseWorldbook(raw []byte, fallbackName string) (Parsed, bool) {
	var envelope worldbookEnvelope
	if json.Unmarshal(raw, &envelope) != nil || len(bytes.TrimSpace(envelope.Entries)) == 0 {
		return Parsed{}, false
	}
	entries, ok := decodeWorldbookEntries(envelope.Entries)
	if !ok {
		return Parsed{}, false
	}
	book := &manifest.CharacterBook{
		Name:        strings.TrimSpace(firstNonEmpty(envelope.Name, fallbackName)),
		Description: strings.TrimSpace(envelope.Description),
		Entries:     make([]manifest.CharacterBookEntry, 0, len(entries)),
	}
	for index, item := range entries {
		entry := item.entry
		keys := cleanStrings(append(append([]string(nil), entry.Key...), entry.Keys...))
		secondary := cleanStrings(append(append([]string(nil), entry.KeySecondary...), entry.SecondaryKeys...))
		name := firstNonEmpty(entry.Name, entry.Comment)
		if name == "" && len(keys) > 0 {
			name = strings.Join(keys, " · ")
		}
		if name == "" {
			name = fmt.Sprintf("Entry %d", index+1)
		}
		enabled := !entry.Disable
		if entry.Enabled != nil {
			enabled = *entry.Enabled
		}
		order := entry.Order
		if entry.InsertionOrder != 0 {
			order = entry.InsertionOrder
		}
		caseSensitive := entry.CaseSensitive
		if entry.WorldInfoCaseSensitive != nil {
			caseSensitive = *entry.WorldInfoCaseSensitive
		}
		book.Entries = append(book.Entries, manifest.CharacterBookEntry{
			Name: strings.TrimSpace(name), Comment: strings.TrimSpace(entry.Comment),
			Keys: keys, SecondaryKeys: secondary, Content: strings.TrimSpace(entry.Content),
			Enabled: enabled, Constant: entry.Constant, Selective: entry.Selective,
			UseRegex: entry.UseRegex, CaseSensitive: caseSensitive, InsertionOrder: order,
		})
		if enabled {
			book.EnabledEntryCount++
		}
	}
	book.EntryCount = len(book.Entries)
	return Parsed{
		Kind: library.ResourceWorldbook, Name: book.Name, Description: book.Description, Worldbook: book,
	}, true
}

func decodeWorldbookEntries(raw json.RawMessage) ([]indexedEntry, bool) {
	var object map[string]worldInfoEntry
	if err := json.Unmarshal(raw, &object); err == nil && object != nil {
		entries := make([]indexedEntry, 0, len(object))
		for key, entry := range object {
			entries = append(entries, indexedEntry{key: key, entry: entry})
		}
		sort.SliceStable(entries, func(i, j int) bool {
			left, right := entries[i].entry.DisplayIndex, entries[j].entry.DisplayIndex
			if left != right {
				return left < right
			}
			leftUID, leftErr := strconv.Atoi(entries[i].key)
			rightUID, rightErr := strconv.Atoi(entries[j].key)
			if leftErr == nil && rightErr == nil {
				return leftUID < rightUID
			}
			return entries[i].key < entries[j].key
		})
		return entries, true
	}
	var array []worldInfoEntry
	if err := json.Unmarshal(raw, &array); err != nil || array == nil {
		return nil, false
	}
	entries := make([]indexedEntry, 0, len(array))
	for index, entry := range array {
		entries = append(entries, indexedEntry{key: strconv.Itoa(index), entry: entry})
	}
	return entries, true
}

type presetSignature struct {
	typeName string
	required [][]string
}

var presetSignatures = []presetSignature{
	{typeName: "openai", required: [][]string{{"prompts", "prompt_order"}, {"chat_completion_source", "openai_model"}}},
	{typeName: "instruct", required: [][]string{{"input_sequence", "output_sequence"}}},
	{typeName: "context", required: [][]string{{"story_string", "example_separator"}}},
	{typeName: "system-prompt", required: [][]string{{"name", "content", "post_history"}}},
	{typeName: "reasoning", required: [][]string{{"name", "prefix", "suffix", "separator"}}},
	{typeName: "textgen", required: [][]string{{"samplers", "sampler_priority"}, {"dry_multiplier", "rep_pen", "temp"}}},
	{typeName: "novel", required: [][]string{{"phrase_rep_pen", "order", "temperature"}}},
	{typeName: "kobold", required: [][]string{{"sampler_order", "rep_pen", "temp"}}},
}

func parsePreset(object map[string]json.RawMessage, fallbackName string) (Parsed, bool) {
	subtype := ""
	for _, signature := range presetSignatures {
		if matchesAnySignature(object, signature.required) {
			subtype = signature.typeName
			break
		}
	}
	if subtype == "" {
		return Parsed{}, false
	}
	name := strings.TrimSpace(readString(object["name"]))
	if name == "" {
		name = strings.TrimSpace(fallbackName)
	}
	preset := projectPreset(object, subtype)
	description := presetDescription(subtype, preset)
	return Parsed{Kind: library.ResourcePreset, Subtype: subtype, Name: name, Description: description, Preset: preset}, true
}

func matchesAnySignature(object map[string]json.RawMessage, signatures [][]string) bool {
	for _, keys := range signatures {
		matches := true
		for _, key := range keys {
			if _, ok := object[key]; !ok {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func readString(raw json.RawMessage) string {
	var value string
	_ = json.Unmarshal(raw, &value)
	return value
}

func cleanStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if value == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
