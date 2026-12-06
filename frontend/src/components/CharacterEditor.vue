<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { ArrowLeft, FileDiff, Plus, RotateCcw, Save, Search, Trash2 } from "@lucide/vue";
import { DialogContent, DialogDescription, DialogPortal, DialogRoot, DialogTitle } from "reka-ui";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import CardTextEditor from "@/components/CardTextEditor.vue";
import CharacterCover from "@/components/CharacterCover.vue";
import { api } from "@/lib/api";
import type { CardEditor, Character, PersonalEdits } from "@/types";

const props = defineProps<{ character: Character }>();
const emit = defineEmits<{ close: []; saved: [] }>();
const document = ref<CardEditor>();
const text = ref<Record<string, string>>({});
const added = ref<string[]>([]);
const selected = ref("");
const query = ref("");
const error = ref("");
const busy = ref(false);
const input = ref<InstanceType<typeof CardTextEditor>>();
const comparing = ref(false);
const categories = ["开场", "角色设定", "世界书", "提示词", "作者说明"] as const;
type Category = typeof categories[number];
const activeCategory = ref<Category>("开场");
function categoryOf(key: string): Category {
  if (key.startsWith("character_book/")) return "世界书";
  if (key === "system_prompt" || key === "post_history_instructions") return "提示词";
  if (key === "creator_notes" || key === "creatorcomment") return "作者说明";
  if (key === "first_mes" || key.startsWith("alternate_greetings/") || key.startsWith("group_only_greetings/") || key.startsWith("new/")) return "开场";
  return "角色设定";
}
const fields = computed(() => [
  ...(document.value?.fields || []),
  ...added.value.map((_, i) => ({ key: `new/${i}`, label: `新增备用开场 ${i + 1}`, original: "" })),
]);
const sections = computed(() => categories.map(name => ({
  name, fields: fields.value.filter(field => categoryOf(field.key) === name),
})).filter(section => section.fields.length || (section.name === "开场" && document.value?.canAdd)));
function openCategory(category: Category) {
  activeCategory.value = category;
  if (!current.value || categoryOf(selected.value) !== category) {
    selected.value = sections.value.find(section => section.name === category)?.fields[0]?.key || "";
  }
}
const current = computed(() => fields.value.find(field => field.key === selected.value));
const isNew = computed(() => selected.value.startsWith("new/"));
function valueOf(key: string) {
  return key.startsWith("new/") ? added.value[Number(key.slice(4))] : text.value[key];
}
const body = computed({
  get: () => valueOf(selected.value) ?? "",
  set: (value: string) => {
    if (isNew.value) added.value[Number(selected.value.slice(4))] = value;
    else text.value[selected.value] = value;
  },
});
const edits = computed<PersonalEdits>(() => {
  const changed: Record<string, string> = {};
  for (const field of document.value?.fields || []) {
    if (text.value[field.key] !== field.original) changed[field.key] = text.value[field.key];
  }
  return { text: changed, added: added.value };
});
const dirty = computed(() => {
  const previous = document.value?.edits;
  return !!previous && (JSON.stringify(added.value) !== JSON.stringify(previous.added || []) ||
    Object.keys({ ...previous.text, ...edits.value.text }).some(key => previous.text?.[key] !== edits.value.text?.[key]));
});
const results = computed(() => {
  const needle = query.value.trim();
  const matches: { key: string; label: string; index: number; context: string }[] = [];
  const candidates = needle ? fields.value : sections.value.find(section => section.name === activeCategory.value)?.fields || [];
  for (const field of candidates) {
    if (!needle) { matches.push({ ...field, index: -1, context: "" }); continue; }
    const value = valueOf(field.key) || "";
    for (let i = value.indexOf(needle); i >= 0; i = value.indexOf(needle, i + needle.length)) {
      matches.push({ ...field, index: i, context: value.slice(Math.max(0, i - 28), i + needle.length + 40) });
      if (matches.length >= 200) return matches;
    }
  }
  return matches;
});
const resultGroups = computed(() => {
  if (!query.value.trim()) return [{ name: activeCategory.value, hits: results.value }];
  return categories.map(name => ({ name, hits: results.value.filter(hit => categoryOf(hit.key) === name) }))
    .filter(group => group.hits.length);
});
async function select(key: string, index = -1) {
  activeCategory.value = categoryOf(key);
  selected.value = key;
  await nextTick();
  input.value?.focusRange(index, query.value.trim().length);
}
function addGreeting() {
  added.value.push(""); query.value = "";
  void select(`new/${added.value.length - 1}`);
}
function removeGreeting() {
  added.value.splice(Number(selected.value.slice(4)), 1);
  openCategory("开场");
}
async function load() {
  error.value = "";
  try {
    const data = await api.editor(props.character.id);
    text.value = Object.fromEntries(data.fields.map(f => [f.key, data.edits.text?.[f.key] ?? f.original]));
    added.value = [...(data.edits.added || [])];
    document.value = data;
    openCategory(sections.value[0]?.name || "开场");
  } catch (e) { error.value = e instanceof Error ? e.message : "读取卡片失败"; }
}
function close() {
  if (!busy.value && (!dirty.value || window.confirm("放弃尚未保存的修改？"))) emit("close");
}
async function save(reset = false) {
  if (!document.value || busy.value) return;
  if (reset && !window.confirm("恢复作者原版？这张卡的个人修改和新增开场都将移除。")) return;
  busy.value = true; error.value = "";
  try {
    await api.saveEdits(props.character.id, document.value.revision, reset ? {} : edits.value);
    emit("saved");
  } catch (e) { error.value = e instanceof Error ? e.message : "保存失败"; }
  finally { busy.value = false; }
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value) event.preventDefault();
}
onMounted(() => { void load(); window.addEventListener("beforeunload", beforeUnload); });
onBeforeUnmount(() => window.removeEventListener("beforeunload", beforeUnload));
</script>

<template>
  <DialogRoot :open="true" @update:open="open => { if (!open) close() }">
    <DialogPortal>
      <DialogContent class="fixed inset-0 z-[80] flex flex-col overflow-hidden bg-shelf-canvas text-shelf-text">
        <header class="flex flex-wrap items-center gap-3 border-b border-shelf-line bg-shelf-surface px-5 py-3 sm:px-8">
          <ShelfButton :icon="ArrowLeft" :disabled="busy" @click="close">返回详情</ShelfButton>
          <div class="size-10 shrink-0 overflow-hidden rounded"><CharacterCover :name="character.name" :src="character.avatarUrl" /></div>
          <div class="min-w-0 flex-1">
            <DialogTitle class="truncate text-base font-semibold">编辑 · {{ character.name }}</DialogTitle>
            <DialogDescription class="truncate text-xs text-shelf-muted">{{ character.sourceFilename }}</DialogDescription>
          </div>
          <ShelfButton :icon="Save" :disabled="busy || !dirty || added.some(v => !v.trim())" @click="save()">{{ busy ? "正在保存…" : "保存修改" }}</ShelfButton>
        </header>
        <div v-if="error" role="alert" class="flex items-center gap-3 border-b border-shelf-line px-5 py-3 text-sm text-shelf-danger">{{ error }}
          <ShelfButton v-if="!document" @click="load">重试</ShelfButton>
        </div>
        <p v-if="!document && !error" role="status" class="p-8 text-shelf-muted">正在读取角色卡…</p>
        <div v-if="document" class="mx-auto grid min-h-0 w-full max-w-[1400px] flex-1 grid-cols-[minmax(220px,28%)_minmax(0,1fr)] max-[650px]:grid-cols-1 max-[650px]:grid-rows-[minmax(200px,38%)_minmax(0,1fr)]">
          <aside class="flex min-h-0 flex-col gap-3 border-r border-shelf-line bg-shelf-surface p-4 max-[650px]:border-b">
            <label class="flex items-center gap-2 rounded-lg border border-shelf-line bg-shelf-canvas px-3 py-2 text-shelf-muted">
              <Search :size="15" /><input v-model="query" type="search" aria-label="查找卡内文本" placeholder="查找卡内文本" class="min-w-0 flex-1 bg-transparent text-sm text-shelf-text outline-none">
            </label>
            <nav v-if="!query.trim()" aria-label="内容分类" class="shelf-scrollbar flex shrink-0 flex-wrap gap-1.5 max-[650px]:flex-nowrap max-[650px]:overflow-x-auto">
              <ShelfButton v-for="section in sections" :key="section.name" class="shrink-0" :class="activeCategory === section.name ? 'bg-shelf-soft text-amber-200' : ''" :aria-pressed="activeCategory === section.name" @click="openCategory(section.name)">
                {{ section.name }} <span class="text-shelf-muted">{{ section.fields.length }}</span>
              </ShelfButton>
            </nav>
            <nav aria-label="可编辑内容" class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto">
              <div v-for="group in resultGroups" :key="group.name">
                <h3 v-if="query.trim()" class="px-3 py-2 text-xs font-semibold text-shelf-muted">{{ group.name }}</h3>
                <button v-for="hit in group.hits" :key="hit.key + ':' + hit.index" type="button" class="block w-full rounded-md px-3 py-2 text-left text-sm hover:bg-shelf-soft" :class="selected === hit.key ? 'bg-shelf-soft text-amber-200' : 'text-shelf-muted'" @click="select(hit.key, hit.index)">
                  {{ hit.label }}<span v-if="hit.context" class="block line-clamp-2 break-all text-xs text-shelf-muted">{{ hit.context }}</span>
                </button>
              </div>
              <p v-if="query.trim() && !results.length" class="p-3 text-sm text-shelf-muted">没有匹配的文本</p>
              <p v-if="query && results.length >= 200" class="p-3 text-xs text-shelf-muted">已显示前 200 处，可继续输入以缩小范围。</p>
            </nav>
            <ShelfButton v-if="document.canAdd && activeCategory === '开场' && !query.trim()" :icon="Plus" :disabled="busy" @click="addGreeting">添加备用开场</ShelfButton>
          </aside>
          <main class="shelf-scrollbar flex min-h-0 flex-col gap-4 overflow-y-auto p-5 sm:p-8">
            <template v-if="current">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h2 id="edit-field-label" class="min-w-0 break-words text-lg font-semibold">{{ current.label }}</h2>
                <ShelfButton v-if="!isNew" :icon="FileDiff" :aria-pressed="comparing" @click="comparing = !comparing">{{ comparing ? "关闭对照" : "对照原文" }}</ShelfButton>
                <ShelfButton v-if="isNew" :icon="Trash2" :disabled="busy" @click="removeGreeting">移除开场</ShelfButton>
              </div>
              <CardTextEditor :key="current.key" ref="input" v-model="body" :original="current.original" :compare="comparing && !isNew" :disabled="busy" />
            </template>
            <ShelfButton v-if="document.revision !== character.sourceHash" :icon="RotateCcw" class="self-start" :disabled="busy" @click="save(true)">恢复作者原版</ShelfButton>
          </main>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
