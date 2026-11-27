<script setup lang="ts">
import { computed, ref } from "vue";
import { Search } from "@lucide/vue";
import ShelfDisclosure from "@/components/ui/ShelfDisclosure.vue";
import PresetFields from "@/components/PresetFields.vue";
import { markerName, visibleWhitespace } from "@/lib/presets";
import type { PresetManifest, PresetPrompt } from "@/types";

const props = defineProps<{ preset: PresetManifest }>();
const profile = ref(0);
const query = ref("");
const groups = computed(() => {
  const definitions = props.preset.prompts ?? [];
  const byID = new Map<string, PresetPrompt[]>();
  for (const prompt of definitions) {
    if (!prompt.identifier) continue;
    const matches = byID.get(prompt.identifier) ?? [];
    matches.push(prompt);
    byID.set(prompt.identifier, matches);
  }
  const included = new Set<PresetPrompt>();
  const order = props.preset.orders?.[profile.value];
  const arranged = (order?.entries ?? []).map((entry, index) => {
    const matches = byID.get(entry.identifier) ?? [];
    const prompt = matches.length === 1 ? matches[0] : undefined;
    if (prompt) included.add(prompt);
    return {
      index, prompt, identifier: entry.identifier, enabled: entry.enabled,
      issue: matches.length > 1 ? "此标识符对应多条定义，见下方提示词目录。" : !prompt ? "文件中没有对应的提示词定义。" : "",
    };
  });
  const remaining = definitions.flatMap((prompt, index) => included.has(prompt) ? [] : [{
    index, prompt, identifier: prompt.identifier, enabled: undefined, issue: "",
  }]);
  return [
    ...(order ? [{ title: "编排顺序", rows: arranged, ordered: true }] : []),
    { title: order ? "当前编排以外的定义" : "提示词目录", rows: remaining, ordered: false },
  ];
});

const visibleGroups = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase();
  return groups.value.map(group => ({ ...group, rows: group.rows.filter(({ prompt, identifier }) =>
    !needle || [identifier, prompt?.name, prompt?.role, prompt?.content, markerName(identifier)]
      .some(value => value?.toLocaleLowerCase().includes(needle)),
  ) }));
});
function title(prompt?: PresetPrompt, identifier?: string) {
  return prompt?.name || markerName(identifier) || identifier || "未命名提示词";
}
function meta(prompt?: PresetPrompt, ordered = false, enabled?: boolean) {
  const parts = [];
  if (prompt?.marker) parts.push("占位项");
  if (prompt?.role) parts.push(prompt.role);
  if (ordered) parts.push(enabled === undefined ? "状态未指定" : enabled ? "启用" : "停用");
  return parts.join(" · ");
}
</script>

<template>
  <div class="min-w-0 space-y-5">
    <div class="flex flex-wrap items-center gap-3">
      <label class="flex min-w-0 grow items-center gap-2 rounded-lg border border-shelf-line bg-shelf-canvas px-3 text-shelf-muted">
        <Search :size="15" aria-hidden="true" />
        <input v-model="query" type="search" aria-label="搜索提示词名称或正文" placeholder="搜索提示词名称或正文" class="h-10 min-w-0 flex-1 bg-transparent text-xs text-shelf-text" />
      </label>
      <label v-if="preset.orders?.length" class="flex max-w-full items-center gap-2 text-xs text-shelf-muted">
        编排
        <select v-model="profile" class="h-10 min-w-0 max-w-full rounded-lg border border-shelf-line bg-shelf-surface px-2 text-shelf-text">
          <option v-for="(order, index) in preset.orders" :key="index" :value="index">{{ index + 1 }}{{ order.characterId ? ' · ID ' + order.characterId : '' }}</option>
        </select>
      </label>
    </div>
    <section v-for="group in visibleGroups.filter(item => item.rows.length)" :key="profile + group.title" class="space-y-2">
      <h3 class="mb-3 text-sm font-medium text-shelf-text">{{ group.title }} <span class="ml-1 text-xs text-shelf-muted">{{ group.rows.length }}</span></h3>
      <ShelfDisclosure v-for="row in group.rows" :key="row.index" :title="title(row.prompt, row.identifier)" :meta="meta(row.prompt, group.ordered, row.enabled)" compact>
        <template v-if="group.ordered" #leading><span class="w-5 shrink-0 font-mono text-xs text-shelf-quiet">{{ row.index + 1 }}</span></template>
        <p v-if="row.identifier" class="mb-2 wrap-anywhere font-mono text-[11px] text-shelf-quiet">{{ row.identifier }}</p>
        <p v-if="row.issue">{{ row.issue }}</p>
        <p v-else-if="row.prompt?.content" class="whitespace-pre-wrap wrap-anywhere text-[14px] leading-7 text-shelf-text-soft">{{ visibleWhitespace(row.prompt.content) || row.prompt.content }}</p>
        <p v-else-if="row.prompt?.marker">占位内容：{{ markerName(row.identifier) || row.prompt.name || row.identifier }}</p>
        <p v-else>此条目没有正文。</p>
        <PresetFields v-if="row.prompt?.fields?.length" :fields="row.prompt.fields" class="mt-4 border-t border-shelf-line pt-3" />
      </ShelfDisclosure>
    </section>
    <p v-if="visibleGroups.every(group => !group.rows.length)" role="status" class="py-4 text-sm text-shelf-muted">{{ query.trim() ? "没有匹配的提示词。" : "这个预设没有提示词条目。" }}</p>
    <p v-else-if="!groups[0].rows.length && groups[0].ordered && !query.trim()" class="text-xs text-shelf-muted">所选编排没有引用提示词。</p>
  </div>
</template>
