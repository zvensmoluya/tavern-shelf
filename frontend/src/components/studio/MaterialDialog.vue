<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from "vue";
import { ArrowLeft, BookPlus, ChevronDown, Import, LoaderCircle, Search } from "@lucide/vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import type { Character, ShelfResource } from "@/types";
import { drafts, estimate, type Draft, type DraftInfo, type Entry, type MaterialKind, type Material, type Opening } from "@/lib/studio";
import StudioDialog from "./StudioDialog.vue";

const props = defineProps<{
  draft: Draft; characters: Character[]; resources: ShelfResource[];
  mode: "entries" | "openings" | "save"; index: number; flush: () => Promise<boolean>;
}>();
const emit = defineEmits<{ close: []; insert: [entries: Entry[], openings: Opening[]]; saved: [message: string] }>();
const savingBook = props.mode === "save";
const sources = [
  { id: "worldbook", name: "世界书" }, { id: "character", name: "角色卡" }, { id: "draft", name: "其他草稿" },
] as const;
const kind = ref<MaterialKind>(props.mode === "openings" ? "character" : "worldbook");
const query = ref("");
const draftList = ref<DraftInfo[]>([]);
const draftError = ref("");
const id = ref("");
const original = ref(false);
const loading = ref(false);
const error = ref("");
const busy = ref(false);
const material = shallowRef<Material>();
const section = ref<"entries" | "openings">(props.mode === "openings" ? "openings" : "entries");
const search = ref("");
const folder = ref("");
const replace = ref(false);
const bookName = ref(props.draft.body.entries[props.index]?.folder || (props.draft.body.name ? props.draft.body.name + "的设定" : ""));
const review = ref<{ fields: string[]; token: string }>();
const selected = ref({ entries: new Set<number>(), openings: new Set<number>() });
const library = computed(() => {
  if (kind.value === "worldbook") return props.resources.filter(r => r.kind === "worldbook")
    .map(r => ({ id: r.id, title: r.name, info: r.sourceFilename }));
  if (kind.value === "character") return props.characters.map(c =>
    ({ id: c.id, title: c.name, info: [c.creator, c.sourceFilename].filter(Boolean).join(" · ") }));
  return draftList.value.filter(d => d.id !== props.draft.id).map(d =>
    ({ id: d.id, title: d.name || "未命名作品", info: new Date(d.updated).toLocaleString() }));
});
const matches = computed(() => library.value.filter(item =>
  (item.title + " " + item.info).toLowerCase().includes(query.value.trim().toLowerCase())));
const personal = computed(() => kind.value === "character" && props.characters.some(c => c.id === id.value && c.personalManifest));
const rows = computed(() => {
  const m = material.value;
  if (!m) return [];
  const needle = search.value.trim().toLowerCase();
  return m[section.value].map((item, i) => {
    const name = item.title || (section.value === "entries" ? "未命名设定" : i === 0 ? "默认开场" : "备用开场 " + i);
    const entry = section.value === "entries" ? m.entries[i] : undefined;
    return { name, text: item.text, entry, i };
  }).filter(row => !needle || [row.name, row.entry?.folder, row.text].some(t => t?.toLowerCase().includes(needle)));
});
const checked = computed(() => selected.value[section.value]);
const all = computed(() => rows.value.length > 0 && rows.value.every(r => checked.value.has(r.i)));
const count = computed(() => selected.value.entries.size + selected.value.openings.size);
const indexes = computed(() => [...selected.value.entries].sort((a, b) => a - b));
const tokens = computed(() => {
  const m = material.value;
  if (!m) return 0;
  return estimate([...indexes.value.map(i => m.entries[i].text), ...[...selected.value.openings].map(i => m.openings[i].text)].join("\n"));
});

onMounted(async () => {
  if (savingBook) {
    material.value = { name: props.draft.name, characterName: "", creator: "", personal: false, entries: props.draft.body.entries, openings: [], warnings: [] };
    if (material.value.entries[props.index]) selected.value.entries.add(props.index);
    return;
  }
  try { draftList.value = await drafts.list(); }
  catch (e) { draftError.value = e instanceof Error ? e.message : "读取草稿失败"; }
});

function changeKind(value: MaterialKind) {
  if (kind.value === value) return;
  kind.value = value;
  query.value = "";
  id.value = "";
}
function choose(value: string) {
  id.value = value;
  original.value = false;
}
watch([kind, id, original], async ([type, source, useOriginal], _, cleanup) => {
  material.value = undefined;
  selected.value = { entries: new Set(), openings: new Set() };
  error.value = search.value = "";
  replace.value = loading.value = false;
  if (!source) return;
  const controller = new AbortController();
  cleanup(() => controller.abort());
  loading.value = true;
  try {
    const m = await drafts.material(type, source, useOriginal, controller.signal);
    if (controller.signal.aborted) return;
    material.value = m;
    folder.value = m.name || "导入设定";
    section.value = m.openings.length && (props.mode === "openings" || !m.entries.length) ? "openings" : "entries";
  } catch (e) {
    if (!controller.signal.aborted) error.value = e instanceof Error ? e.message : "读取素材失败";
  } finally { if (!controller.signal.aborted) loading.value = false; }
});
watch([bookName, indexes], () => { review.value = undefined; });
watch(section, () => { search.value = ""; });

function toggleAll() {
  const next = new Set(checked.value);
  const clear = all.value;
  for (const row of rows.value) {
    if (clear) next.delete(row.i);
    else next.add(row.i);
  }
  selected.value[section.value] = next;
}

async function submit() {
  const m = material.value;
  if (!m || !count.value || busy.value) return;
  if (!savingBook) {
    const copyText = (s: string) => replace.value && m.characterName ? s.replaceAll("{{char}}", () => m.characterName) : s;
    const entries = indexes.value.map(i => {
      const entry = m.entries[i];
      return { ...entry, text: copyText(entry.text), folder: folder.value.trim(), keys: [...entry.keys] };
    });
    const openings = m.openings.filter((_, i) => selected.value.openings.has(i)).map(o => ({ ...o, text: copyText(o.text) }));
    const body = props.draft.body;
    const merged = { ...body, entries: body.entries.concat(entries), openings: body.openings.concat(openings) };
    if (new Blob([JSON.stringify(merged)]).size > 64 * 1024 * 1024) {
      error.value = "导入后草稿会超过 64 MiB 保存上限，请减少所选条目。";
      return;
    }
    emit("insert", entries, openings);
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    if (!await props.flush()) throw new Error("草稿保存失败，请返回工作台检查后重试。");
    const result = await drafts.saveBook(props.draft, bookName.value.trim(), indexes.value, review.value?.token);
    if ("review" in result) review.value = result.review;
    else emit("saved", result.duplicate ? "这份世界书已在库中" : "已另存为「" + result.name + "」");
  } catch (e) { error.value = e instanceof Error ? e.message : "另存失败"; }
  finally { busy.value = false; }
}
</script>

<template>
  <StudioDialog wide :busy="busy" :title="savingBook ? '另存为独立世界书' : '从素材库导入'"
    :description="savingBook ? '选中的设定会复制到书架的世界书分类，草稿内容保留。' : '将选中内容复制到当前草稿，来源保持独立。开场会追加到现有开场之后。'" @close="emit('close')">
    <div class="flex h-full min-h-0 text-xs">
      <aside v-if="!savingBook" class="flex min-h-0 w-full shrink-0 flex-col gap-3 border-r border-shelf-line bg-shelf-rail p-3 sm:w-[34%]" :class="id && 'max-sm:hidden'">
        <div class="grid grid-cols-3 rounded-lg bg-shelf-surface p-1">
          <button v-for="s in sources" :key="s.id" class="rounded-md py-2" :aria-pressed="kind === s.id"
            :class="kind === s.id ? 'bg-shelf-soft text-amber-200' : 'text-shelf-muted hover:text-shelf-text'" @click="changeKind(s.id)">{{ s.name }}</button>
        </div>
        <label class="flex items-center gap-2 rounded-lg border border-shelf-line px-3 py-2 text-shelf-muted">
          <Search :size="14" /><input v-model="query" class="min-w-0 flex-1 bg-transparent outline-none" type="search" placeholder="搜索素材" aria-label="搜索素材">
        </label>
        <div class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto">
          <button v-for="item in matches" :key="item.id" class="mb-1 block w-full rounded-lg px-3 py-2.5 text-left"
            :class="item.id === id ? 'bg-amber-200/10 text-amber-200' : 'hover:bg-shelf-soft'" @click="choose(item.id)">
            <span class="block truncate text-sm">{{ item.title }}</span>
            <span class="mt-1 block truncate text-[11px] text-shelf-muted">{{ item.info }}</span>
          </button>
          <p v-if="!matches.length" class="p-4 text-center leading-6 text-shelf-muted">{{ kind === "draft" && draftError || (query ? "没有匹配的素材" : "暂无可用素材") }}</p>
        </div>
      </aside>
      <section class="flex min-h-0 min-w-0 flex-1 flex-col" :class="!id && !savingBook && 'max-sm:hidden'">
        <div v-if="!savingBook && id" class="flex flex-wrap items-center gap-2 border-b border-shelf-line px-4 py-2">
          <ShelfButton :icon="ArrowLeft" variant="quiet" class="sm:!hidden" @click="choose('')">素材</ShelfButton>
          <h3 class="min-w-0 flex-1 truncate text-sm font-medium">{{ material?.name || (loading ? "读取中…" : "未命名素材") }}<span v-if="material?.creator" class="ml-2 text-xs text-shelf-muted">{{ material.creator }}</span></h3>
          <select v-if="personal" v-model="original" aria-label="素材来源版本" class="rounded-md bg-shelf-soft p-2"><option :value="false">个人修订</option><option :value="true">作者原版</option></select>
        </div>
        <div v-if="!material" class="grid flex-1 place-content-center p-6 text-shelf-muted">
          <LoaderCircle v-if="loading" :size="22" class="animate-spin" aria-label="正在读取素材" />
          <p v-else-if="!error">选择左侧素材，预览并勾选要导入的内容</p>
        </div>
        <template v-else>
          <div class="flex flex-wrap items-center gap-2 border-b border-shelf-line px-4 py-2">
            <button v-for="tab in (['entries', 'openings'] as const)" v-show="tab === 'entries' || material.openings.length" :key="tab"
              :aria-pressed="section === tab" class="py-2 pr-1" :class="section === tab ? 'text-amber-200' : 'text-shelf-muted'" @click="section = tab">
              {{ tab === 'entries' ? "设定" : "开场" }} {{ selected[tab].size }} / {{ material[tab].length }}
            </button>
            <input v-model="search" type="search" aria-label="搜索条目和正文" placeholder="搜索条目和正文" class="studio-input !w-auto min-w-20 flex-1 !py-1.5">
            <button class="py-2 text-shelf-text-soft hover:text-amber-200" :disabled="busy || !rows.length" @click="toggleAll">{{ all ? "取消全选" : search ? "全选匹配" : "全选" }}</button>
          </div>
          <div :key="id + section" class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto px-4">
            <p v-if="!rows.length" class="py-10 text-center text-shelf-muted">没有可选的条目</p>
            <div v-for="row in rows" :key="row.i" class="flex items-start gap-3 border-b border-shelf-line py-3">
              <input v-model="selected[section]" type="checkbox" :value="row.i" :aria-label="row.name" :disabled="busy" class="mt-1 size-4 shrink-0 accent-amber-200">
              <details class="group min-w-0 flex-1">
                <summary class="cursor-pointer list-none">
                  <span class="flex items-center gap-2">
                    <span class="min-w-0 flex-1 truncate text-sm text-shelf-text-soft"><span v-if="row.entry?.folder" class="mr-2 text-xs text-shelf-muted">{{ row.entry.folder }} /</span>{{ row.name }}</span>
                    <span v-if="row.entry" class="text-[11px] text-shelf-muted">{{ !row.entry.enabled ? "已关闭" : row.entry.constant ? "常驻" : "关键词" }}</span>
                    <ChevronDown :size="14" class="text-shelf-muted group-open:rotate-180" />
                  </span>
                  <span class="mt-1 block truncate text-shelf-muted group-open:hidden">{{ row.text || "空白正文" }}</span>
                </summary>
                <p v-if="row.entry?.keys.length" class="mt-2 break-words text-amber-100/80">{{ row.entry.keys.join(" · ") }}</p>
                <p class="mt-2 whitespace-pre-wrap break-words text-sm leading-7 text-shelf-text-soft">{{ row.text || "空白正文" }}</p>
              </details>
            </div>
          </div>
          <div class="max-h-[40%] shrink-0 space-y-2 overflow-y-auto border-t border-shelf-line bg-shelf-rail px-4 py-3">
            <label v-if="savingBook" class="flex items-center gap-3">书名<input v-model="bookName" maxlength="120" :disabled="busy" class="studio-input min-w-0 flex-1 !py-2" placeholder="给这组设定起个名字"></label>
            <template v-else>
              <label v-if="material.entries.length" class="flex items-center gap-3">设定分组<input v-model="folder" class="studio-input min-w-0 flex-1 !py-2" placeholder="留空则不分组"></label>
              <label v-if="kind !== 'worldbook' && material.characterName" class="flex items-center gap-2 text-shelf-text-soft">
                <input v-model="replace" type="checkbox" class="accent-amber-200"><span class="truncate">将正文中的 <code v-pre>{{char}}</code> 替换为「{{ material.characterName }}」</span>
              </label>
              <p v-if="material.warnings.length" class="break-words leading-5 text-amber-200">{{ material.warnings.join("。") }}</p>
            </template>
            <p v-if="review" class="break-words leading-5 text-amber-200">以下设置仅能保留在内嵌原始数据中。{{ review.fields.join("、") }}</p>
          </div>
        </template>
        <p v-if="error" role="alert" class="break-words px-4 py-3 text-red-300">{{ error }}</p>
      </section>
    </div>
    <template #footer>
      <span class="mr-auto text-xs text-shelf-muted">已选 {{ count }} 条 · 约 {{ tokens.toLocaleString() }} tokens</span>
      <ShelfButton variant="quiet" class="max-sm:!hidden" :disabled="busy" @click="emit('close')">取消</ShelfButton>
      <ShelfButton :icon="savingBook ? BookPlus : Import" class="!bg-amber-200 !text-shelf-canvas hover:!bg-amber-100" :disabled="busy || !count || (savingBook && !bookName.trim())" @click="submit">
        {{ busy ? "正在保存…" : savingBook ? review ? "保留并另存" : "保存到世界书" : "导入所选" }}
      </ShelfButton>
    </template>
  </StudioDialog>
</template>
