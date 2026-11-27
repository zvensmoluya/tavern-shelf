<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from "vue";
import { RotateCw, Search } from "@lucide/vue";
import PresetFields from "@/components/PresetFields.vue";
import PresetPrompts from "@/components/PresetPrompts.vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import { api } from "@/lib/api";
import { fieldName, sectionNames } from "@/lib/presets";
import type { PresetManifest } from "@/types";

const props = defineProps<{ id: string; subtype?: string }>();
const preset = ref<PresetManifest>();
const error = ref("");
const selected = ref("");
const controller = new AbortController();
onMounted(load);
onBeforeUnmount(() => controller.abort());
async function load() {
  error.value = "";
  try {
    const resource = await api.getResource(props.id, controller.signal);
    if (!resource.preset) throw new Error("缺少预设内容");
    preset.value = resource.preset;
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause instanceof Error ? cause.message : "未知错误";
  }
}

const categories = computed(() => {
  const sections = preset.value?.sections ?? [];
  const sampling = ["textgen", "novel", "kobold"].includes(props.subtype ?? "");
  const definitions = [
    { key: "prompts", title: "提示词", sections: [] as string[] },
    { key: "text", title: "模板", sections: ["templates", "messages"] },
    { key: "settings", title: "参数", sections: ["samplers", "sampling", "model", "formatting"] },
    { key: "extensions", title: "扩展", sections: ["extensions"] },
    { key: "other", title: "其他字段", sections: ["other"] },
  ];
  if (sampling) definitions.sort((a, b) => Number(b.key === "settings") - Number(a.key === "settings"));
  return definitions.map(group => ({ ...group, sections: group.sections.flatMap(key => sections.filter(section => section.key === key)) }))
    .filter(group => group.sections.length || (group.key === "prompts" && (preset.value?.prompts?.length || preset.value?.orders?.length)));
});
const active = computed(() => categories.value.find(item => item.key === selected.value) ?? categories.value[0]);
const fieldQuery = ref("");
watch(selected, () => { fieldQuery.value = ""; });
const sections = computed(() => {
  const groups = active.value?.sections ?? [];
  const needle = fieldQuery.value.trim().toLocaleLowerCase();
  if (!needle) return groups;
  return groups.map(section => ({
    ...section,
    fields: section.fields.filter(field => [field.key, fieldName(field.key), field.value, ...(field.entries ?? []).map(entry => entry.name)]
      .some(value => value.toLocaleLowerCase().includes(needle))),
  })).filter(section => section.fields.length);
});
</script>

<template>
  <div v-if="error" role="alert" class="space-y-3">
    <p class="wrap-anywhere text-sm text-shelf-muted">无法读取预设详情：{{ error }}</p>
    <ShelfButton :icon="RotateCw" @click="load">重试</ShelfButton>
  </div>
  <p v-else-if="!preset" role="status" class="text-sm text-shelf-muted">正在读取预设…</p>
  <div v-else-if="active" class="min-w-0 space-y-5">
    <nav v-if="categories.length > 1" aria-label="预设内容" class="flex flex-wrap gap-1 border-b border-shelf-line pb-3">
      <ShelfButton v-for="category in categories" :key="category.key" :variant="active.key === category.key ? 'default' : 'quiet'" :aria-pressed="active.key === category.key" @click="selected = category.key">{{ category.title }}</ShelfButton>
    </nav>
    <PresetPrompts v-if="preset.prompts?.length || preset.orders?.length" v-show="active.key === 'prompts'" :preset="preset" />
    <label v-if="active.sections.reduce((total, section) => total + section.fields.length, 0) > 8" class="flex items-center gap-2 rounded-lg border border-shelf-line bg-shelf-canvas px-3 text-shelf-muted">
      <Search :size="15" aria-hidden="true" />
      <input v-model="fieldQuery" type="search" aria-label="筛选当前分类字段" placeholder="筛选当前分类的字段名或内容" class="h-10 min-w-0 flex-1 bg-transparent text-xs text-shelf-text" />
    </label>
    <p v-if="fieldQuery && !sections.length" role="status" class="text-sm text-shelf-muted">没有匹配的字段。</p>
    <section v-for="section in sections" :key="section.key" class="rounded-lg border border-shelf-line bg-shelf-canvas p-4 sm:p-5">
      <h3 class="mb-4 text-[15px] font-semibold text-shelf-text">{{ sectionNames[section.key] }}</h3>
      <PresetFields :fields="section.fields" :section="section.key" />
    </section>
  </div>
  <p v-else role="status" class="text-sm text-shelf-muted">这个预设没有可显示的条目。</p>
</template>
