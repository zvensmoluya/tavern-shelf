package resource

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
)

// RebuildPreset reads only the managed source identified by the stored hash.
func RebuildPreset(root, relativePath, hash, name string) (Parsed, error) {
	file, err := os.OpenInRoot(root, relativePath)
	if err != nil {
		return Parsed{}, fmt.Errorf("open managed preset: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxResourceSize {
		return Parsed{}, fmt.Errorf("invalid managed preset source %q", relativePath)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxResourceSize+1))
	if err != nil {
		return Parsed{}, fmt.Errorf("read managed preset: %w", err)
	}
	digest := sha256.Sum256(raw)
	if len(raw) > maxResourceSize || hex.EncodeToString(digest[:]) != hash {
		return Parsed{}, fmt.Errorf("managed preset does not match its recorded source hash")
	}
	parsed, err := ParseJSON(raw, name)
	if err != nil {
		return Parsed{}, fmt.Errorf("rebuild preset: %w", err)
	}
	if parsed.Preset == nil {
		return Parsed{}, ErrUnsupported
	}
	return parsed, nil
}

// Keep related template pieces together. Additional keys are still readable in
// the other section, including settings from extensions or newer exporters.
var presetSections = []struct {
	key  string
	keys string
}{
	{"templates", "content post_history story_string_prefix story_string story_string_suffix example_separator chat_start prefix suffix separator system_sequence system_suffix last_system_sequence first_input_sequence input_sequence input_suffix last_input_sequence first_output_sequence output_sequence output_suffix last_output_sequence stop_sequence user_alignment_message activation_regex"},
	{"messages", "wi_format scenario_format personality_format new_chat_prompt new_group_chat_prompt new_example_chat_prompt group_nudge_prompt continue_nudge_prompt continue_postfix impersonation_prompt assistant_impersonation assistant_prefill send_if_empty negative_prompt grammar grammar_string json_schema"},
	{"sampling", "temperature temp top_p top_k top_a min_p typical_p typical tfs tfs_z epsilon_cutoff eta_cutoff min_length top_n_sigma frequency_penalty presence_penalty repetition_penalty phrase_rep_pen rep_pen rep_pen_range rep_pen_slope dry_multiplier dry_base dry_allowed_length dry_sequence_breakers seed n tail_free_sampling repetition_penalty_range repetition_penalty_slope repetition_penalty_frequency repetition_penalty_presence mirostat mirostat_mode mirostat_tau mirostat_eta do_sample dynatemp min_temp max_temp dynatemp_exponent smoothing_factor smoothing_curve dry_penalty_last_n xtc_threshold xtc_probability logit_bias"},
	{"samplers", "samplers sampler_priority samplers_priorities sampler_order order"},
	{"model", "chat_completion_source openai_max_context max_context max_context_length openai_max_tokens max_tokens max_length genamt max_context_unlocked stream_openai"},
	{"formatting", "wrap macro skip_examples names_behavior use_stop_strings names_as_stop_strings sequences_as_stop_strings system_same_as_user story_string_position story_string_depth story_string_role always_force_name2 trim_sentences single_line use_sysprompt squash_system_messages continue_prefill"},
}

func projectPreset(object map[string]json.RawMessage, subtype string) *manifest.Preset {
	preset := &manifest.Preset{SchemaVersion: manifest.PresetSchemaVersion}
	remaining := maps.Clone(object)
	delete(remaining, "name")
	if prompts, ok := rawArray(object["prompts"]); ok {
		delete(remaining, "prompts")
		for _, raw := range prompts {
			preset.Prompts = append(preset.Prompts, projectPrompt(raw))
		}
	}
	if orders, ok := rawArray(object["prompt_order"]); ok {
		var allReadable bool
		preset.Orders, allReadable = projectOrders(orders)
		if allReadable {
			delete(remaining, "prompt_order")
		}
	}
	for _, spec := range presetSections {
		section := manifest.PresetSection{Key: spec.key}
		keys := strings.Fields(spec.keys)
		if subtype == "novel" {
			switch spec.key {
			case "templates":
				keys = slices.DeleteFunc(keys, func(key string) bool { return key == "prefix" })
			case "model":
				keys = append(keys, "prefix")
			}
		}
		if spec.key == "model" {
			for _, key := range slices.Sorted(maps.Keys(remaining)) {
				if strings.HasSuffix(key, "_model") {
					keys = append(keys, key)
				}
			}
		}
		for _, key := range keys {
			if raw, ok := remaining[key]; ok {
				section.Fields = append(section.Fields, presetField(key, raw))
				delete(remaining, key)
			}
		}
		if len(section.Fields) > 0 {
			preset.Sections = append(preset.Sections, section)
		}
	}
	if raw, exists := remaining["extensions"]; exists {
		delete(remaining, "extensions")
		fields := extensionFields(raw)
		if len(fields) > 0 {
			preset.Sections = append(preset.Sections, manifest.PresetSection{Key: "extensions", Fields: fields})
		}
	}
	if len(remaining) > 0 {
		preset.Sections = append(preset.Sections, manifest.PresetSection{Key: "other", Fields: sortedFields(remaining)})
	}
	return preset
}

func projectOrders(orders []json.RawMessage) ([]manifest.PresetOrder, bool) {
	var result []manifest.PresetOrder
	allReadable := true
	for _, raw := range orders {
		var group struct {
			CharacterID json.RawMessage `json:"character_id"`
			Order       json.RawMessage `json:"order"`
		}
		if json.Unmarshal(raw, &group) != nil {
			allReadable = false
			continue
		}
		items, ok := rawArray(group.Order)
		if !ok {
			allReadable = false
			continue
		}
		order := manifest.PresetOrder{Entries: []manifest.PresetReference{}}
		if len(group.CharacterID) != 0 {
			order.CharacterID = presetField("character_id", group.CharacterID).Value
		}
		for _, item := range items {
			var ref manifest.PresetReference
			if json.Unmarshal(item, &ref) != nil {
				ref.Enabled = nil
				allReadable = false
			}
			if ref.Identifier == "" {
				allReadable = false
			}
			order.Entries = append(order.Entries, ref)
		}
		result = append(result, order)
	}
	return result, allReadable
}

func extensionFields(raw json.RawMessage) []manifest.PresetField {
	var extensions map[string]json.RawMessage
	if json.Unmarshal(raw, &extensions) != nil || extensions == nil {
		return []manifest.PresetField{presetField("extensions", raw)}
	}
	var fields []manifest.PresetField
	for _, key := range slices.Sorted(maps.Keys(extensions)) {
		value := extensions[key]
		if key == "regex_scripts" {
			var scripts []map[string]json.RawMessage
			if json.Unmarshal(value, &scripts) == nil && len(scripts) > 0 {
				field := manifest.PresetField{Key: key, Format: "entries"}
				for _, script := range scripts {
					name := readString(script["scriptName"])
					if name != "" {
						delete(script, "scriptName")
					}
					field.Entries = append(field.Entries, manifest.PresetEntry{Name: name, Fields: sortedFields(script)})
				}
				fields = append(fields, field)
				continue
			}
		}
		fields = append(fields, presetField(key, value))
	}
	return fields
}

func rawArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	var items []json.RawMessage
	ok := json.Unmarshal(raw, &items) == nil && items != nil
	return items, ok
}

func projectPrompt(raw json.RawMessage) manifest.PresetPrompt {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return manifest.PresetPrompt{Fields: []manifest.PresetField{presetField("prompt", raw)}}
	}
	var prompt manifest.PresetPrompt
	for key, target := range map[string]*string{
		"identifier": &prompt.Identifier, "name": &prompt.Name, "role": &prompt.Role, "content": &prompt.Content,
	} {
		if value := fields[key]; len(value) > 0 && value[0] == '"' && json.Unmarshal(value, target) == nil {
			delete(fields, key)
		}
	}
	if raw := fields["marker"]; bytes.Equal(raw, []byte("true")) || bytes.Equal(raw, []byte("false")) {
		prompt.Marker = string(raw) == "true"
		delete(fields, "marker")
	}
	prompt.Fields = sortedFields(fields)
	return prompt
}

func sortedFields(object map[string]json.RawMessage) []manifest.PresetField {
	var fields []manifest.PresetField
	for _, key := range slices.Sorted(maps.Keys(object)) {
		fields = append(fields, presetField(key, object[key]))
	}
	return fields
}

func presetField(key string, raw json.RawMessage) manifest.PresetField {
	field := manifest.PresetField{Key: key}
	switch raw[0] {
	case '"':
		field.Value = readString(raw)
	case '{', '[':
		// Keep large/deep extension payloads in their original formatting.
		field.Value, field.Format = string(raw), "json"
		if len(raw) <= 16<<10 && bytes.Count(raw, []byte("{"))+bytes.Count(raw, []byte("[")) <= 64 {
			var pretty bytes.Buffer
			_ = json.Indent(&pretty, raw, "", "  ")
			field.Value = pretty.String()
		}
	default:
		field.Value, field.Format = string(raw), "literal"
	}
	return field
}

func presetDescription(subtype string, preset *manifest.Preset) string {
	if subtype == "openai" && (len(preset.Prompts) > 0 || len(preset.Orders) > 0) {
		parts := []string{fmt.Sprintf("%d 条提示词 · %d 组编排", len(preset.Prompts), len(preset.Orders))}
		for _, prompt := range preset.Prompts {
			if !prompt.Marker && prompt.Name != "" {
				parts = append(parts, previewText(prompt.Name))
				if len(parts) == 3 {
					break
				}
			}
		}
		return strings.Join(parts, " · ")
	}
	var parts []string
	for _, section := range preset.Sections {
		switch section.Key {
		case "templates":
			for _, field := range section.Fields {
				if preview := previewText(field.Value); preview != "" {
					return fmt.Sprintf("%d 个模板字段 · %s", len(section.Fields), preview)
				}
			}
			parts = append(parts, fmt.Sprintf("%d 个模板字段", len(section.Fields)))
		case "sampling":
			parts = append(parts, fmt.Sprintf("%d 项采样参数", len(section.Fields)))
			for _, field := range section.Fields {
				if field.Key == "temperature" || field.Key == "temp" {
					parts = append(parts, "温度 "+previewText(field.Value))
					break
				}
			}
		case "model":
			parts = append(parts, fmt.Sprintf("%d 项模型设置", len(section.Fields)))
		}
	}
	return strings.Join(parts, " · ")
}

func previewText(value string) string {
	count := 0
	for index := range value {
		if count == 56 {
			return strings.Join(strings.Fields(value[:index]), " ") + "…"
		}
		count++
	}
	return strings.Join(strings.Fields(value), " ")
}
