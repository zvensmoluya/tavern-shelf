export const presetTypes: Record<string, string> = {
  openai: "Chat Completion", instruct: "指令模板 · Instruct", context: "上下文模板 · Context",
  "system-prompt": "系统提示词", reasoning: "推理模板", textgen: "文本生成 · Text Generation",
  novel: "NovelAI", kobold: "Kobold",
};

export const sectionNames: Record<string, string> = {
  templates: "模板正文", messages: "消息与场景模板", sampling: "采样参数", samplers: "采样器顺序",
  model: "模型与请求", formatting: "格式控制", extensions: "扩展内容", other: "其他字段",
};

const fieldLabels: Record<string, string> = {
  content: "系统提示词", post_history: "历史记录后指令", story_string: "故事模板", story_string_prefix: "故事模板前缀",
  story_string_suffix: "故事模板后缀", chat_start: "对话开头", example_separator: "示例分隔符",
  input_sequence: "用户输入前缀", output_sequence: "助手回复前缀", system_sequence: "系统消息前缀",
  first_input_sequence: "首次输入前缀", last_input_sequence: "末次输入前缀", first_output_sequence: "首次回复前缀",
  last_output_sequence: "末次回复前缀", last_system_sequence: "末次系统消息前缀", stop_sequence: "停止序列",
  input_suffix: "用户输入后缀", output_suffix: "助手回复后缀", system_suffix: "系统消息后缀",
  prefix: "前缀", suffix: "后缀", separator: "分隔符", user_alignment_message: "用户对齐消息", activation_regex: "激活条件",
  wi_format: "世界书格式", scenario_format: "场景格式", personality_format: "性格格式",
  new_chat_prompt: "新对话", new_group_chat_prompt: "新群聊", new_example_chat_prompt: "新示例对话",
  group_nudge_prompt: "群聊提示", continue_nudge_prompt: "续写提示", continue_postfix: "续写后缀",
  impersonation_prompt: "代写提示", assistant_impersonation: "代写预填", assistant_prefill: "助手预填", send_if_empty: "空消息替代文本",
  temperature: "温度", temp: "温度", repetition_penalty: "重复惩罚", rep_pen: "重复惩罚", rep_pen_range: "重复惩罚范围",
  rep_pen_slope: "重复惩罚斜率", phrase_rep_pen: "短语重复惩罚", frequency_penalty: "频率惩罚", presence_penalty: "存在惩罚",
  top_p: "Top P", top_k: "Top K", top_a: "Top A", min_p: "Min P", seed: "随机种子", n: "候选回复数",
  samplers: "采样器", order: "执行顺序", sampler_order: "执行顺序", sampler_priority: "采样器优先级",
  chat_completion_source: "接口来源", openai_max_context: "上下文上限", max_context: "上下文上限", max_context_length: "上下文上限",
  openai_max_tokens: "回复长度上限", max_tokens: "回复长度上限", max_length: "生成长度上限", genamt: "生成长度",
  wrap: "序列换行", macro: "展开宏", skip_examples: "跳过示例", names_behavior: "角色名处理", use_stop_strings: "使用停止字符串",
  findRegex: "查找表达式", replaceString: "替换文本", disabled: "停用", placement: "适用位置", trimStrings: "裁剪字符串",
  promptOnly: "仅用于提示词", markdownOnly: "仅用于显示", runOnEdit: "编辑时运行", negative_prompt: "负面提示词",
  grammar: "语法约束", grammar_string: "语法约束", json_schema: "输出结构", samplers_priorities: "采样器优先级",
  system_prompt: "系统提示词标记", injection_position: "插入位置", injection_depth: "聊天深度", injection_order: "同层顺序",
  injection_trigger: "触发条件", forbid_overrides: "禁止覆盖", regex_scripts: "正则脚本",
};

const markers: Record<string, string> = {
  worldInfoBefore: "前置世界书", worldInfoAfter: "后置世界书", charDescription: "角色描述",
  charPersonality: "角色性格", personaDescription: "用户设定", scenario: "场景", dialogueExamples: "对话示例", chatHistory: "聊天历史",
};

export function fieldName(key: string) {
  return Object.hasOwn(fieldLabels, key) ? fieldLabels[key] : "";
}

export function markerName(identifier?: string) {
  return identifier && Object.hasOwn(markers, identifier) ? markers[identifier] : "";
}

export function visibleWhitespace(value: string) {
  if (!value.length) return "空字符串";
  if (value.trim().length) return "";
  return JSON.stringify(value).slice(1, -1).replace(/ /g, "␠");
}
