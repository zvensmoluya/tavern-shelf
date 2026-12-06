package resource

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

// Character cards and standalone World Info use different keys for several
// activation and placement rules. originalData is the complete embedded book.
var worldInfoExtensions = map[string]string{
	"position": "position", "depth": "depth", "role": "role", "probability": "probability", "useProbability": "useProbability",
	"selectiveLogic": "selectiveLogic", "exclude_recursion": "excludeRecursion", "prevent_recursion": "preventRecursion", "delay_until_recursion": "delayUntilRecursion",
	"display_index": "displayIndex", "outlet_name": "outletName", "group": "group", "group_override": "groupOverride", "group_weight": "groupWeight",
	"scan_depth": "scanDepth", "case_sensitive": "caseSensitive", "match_whole_words": "matchWholeWords", "use_group_scoring": "useGroupScoring",
	"automation_id": "automationId", "vectorized": "vectorized", "sticky": "sticky", "cooldown": "cooldown", "delay": "delay", "triggers": "triggers", "ignore_budget": "ignoreBudget",
	"match_persona_description": "matchPersonaDescription", "match_character_description": "matchCharacterDescription", "match_character_personality": "matchCharacterPersonality",
	"match_character_depth_prompt": "matchCharacterDepthPrompt", "match_scenario": "matchScenario", "match_creator_notes": "matchCreatorNotes",
	"character_filter": "characterFilter",
}

type bookObject = map[string]json.RawMessage

func StandaloneWorldbook(raw json.RawMessage, name string) ([]byte, []string, error) {
	var book bookObject
	if err := json.Unmarshal(raw, &book); err != nil {
		return nil, nil, err
	}
	var entries []bookObject
	if err := json.Unmarshal(book["entries"], &entries); err != nil || entries == nil {
		return nil, nil, errors.New("世界书的条目列表格式异常，无法安全另存")
	}
	ids := make([]int64, len(entries))
	used := map[int64]bool{}
	for i, e := range entries {
		if e == nil {
			return nil, nil, fmt.Errorf("第 %d 个世界书条目不是对象", i+1)
		}
		ids[i] = -1
		if id, exists := e["id"]; exists {
			n, err := strconv.ParseInt(string(id), 10, 64)
			if err != nil || n < 0 || n > 1<<53-1 || used[n] {
				return nil, nil, fmt.Errorf("第 %d 个条目的 ID 无效或重复，无法安全另存", i+1)
			}
			ids[i] = n
			used[n] = true
		}
	}
	native := map[string]bookObject{}
	unsupported := map[string]bool{}
	for k, v := range book {
		switch k {
		case "name", "entries", "description":
			continue
		case "extensions":
			if string(v) == "{}" {
				continue
			}
		}
		unsupported["世界书."+k] = true
	}
	nextID := int64(0)
	for i, e := range entries {
		id := ids[i]
		if id < 0 {
			for used[nextID] {
				nextID++
			}
			id = nextID
			used[id] = true
		}
		row, err := worldInfoEntryFromCard(e, id, i, unsupported)
		if err != nil {
			return nil, nil, fmt.Errorf("第 %d 个条目：%w", i+1, err)
		}
		native[strconv.FormatInt(id, 10)] = row
	}
	output := map[string]any{"name": name, "entries": native, "originalData": raw}
	if description := book["description"]; description != nil {
		output["description"] = description
	}
	encoded, err := json.Marshal(output)
	warnings := make([]string, 0, len(unsupported))
	for key := range unsupported {
		warnings = append(warnings, key)
	}
	sort.Strings(warnings)
	return encoded, warnings, err
}

func worldInfoEntryFromCard(entry bookObject, id int64, index int, unsupported map[string]bool) (bookObject, error) {
	row := bookObject{
		"uid": json.RawMessage(strconv.FormatInt(id, 10)), "displayIndex": json.RawMessage(strconv.Itoa(index)),
		"key": json.RawMessage("[]"), "keysecondary": json.RawMessage("[]"), "disable": json.RawMessage("true"),
		"position": json.RawMessage("1"), "depth": json.RawMessage("4"), "useProbability": json.RawMessage("true"),
		"probability": json.RawMessage("100"), "selectiveLogic": json.RawMessage("0"), "groupWeight": json.RawMessage("100"),
	}
	for key, value := range entry {
		switch key {
		case "id", "extensions":
			continue
		case "keys":
			row["key"] = value
		case "secondary_keys":
			row["keysecondary"] = value
		case "insertion_order":
			row["order"] = value
		case "case_sensitive":
			row["caseSensitive"] = value
			row[key] = value
		case "enabled":
			if string(value) != "true" && string(value) != "false" {
				return nil, errors.New("启用状态格式异常")
			}
			row["disable"] = json.RawMessage(strconv.FormatBool(string(value) == "false"))
		case "position":
			switch string(value) {
			case `"before_char"`:
				row[key] = json.RawMessage("0")
			case `"after_char"`:
				row[key] = json.RawMessage("1")
			default:
				unsupported["条目.position"] = true
			}
		case "use_regex":
			row[key] = value
			if string(value) == "true" {
				unsupported["条目.use_regex"] = true
			}
		case "constant", "selective", "content", "name", "comment":
			row[key] = value
		default:
			unsupported["条目."+key] = true
		}
	}
	if raw := entry["extensions"]; raw != nil {
		var ext bookObject
		if err := json.Unmarshal(raw, &ext); err != nil {
			return nil, errors.New("条目的扩展字段不是对象")
		}
		row["extensions"] = raw
		for key, value := range ext {
			if target, ok := worldInfoExtensions[key]; ok {
				if string(value) != "null" {
					row[target] = value
				}
			} else {
				unsupported["条目.extensions."+key] = true
			}
		}
	}
	if row["comment"] == nil && row["name"] != nil {
		row["comment"] = row["name"]
	}
	return row, nil
}
