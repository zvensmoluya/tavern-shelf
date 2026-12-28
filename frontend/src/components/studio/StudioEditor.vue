<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import {
  ArrowLeft, ArrowDown, ArrowRight, ArrowUp, BookOpen, Check, ChevronDown, Circle, Copy, Download,
  BookPlus, Folder, GripVertical, Import, LibraryBig, ListTree, Merge, PanelLeftClose,
  Pencil, Plus, QrCode, Scissors, Search, Settings2, Sparkles, Trash2, X,
} from "@lucide/vue";
import { PopoverRoot, PopoverTrigger, PopoverContent, PopoverPortal, SwitchRoot, SwitchThumb } from "reka-ui";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import ShelfIconButton from "@/components/ui/ShelfIconButton.vue";
import CardTextEditor from "@/components/CardTextEditor.vue";
import { builtIn, estimate, newEntry, newStyle, type Draft, type Entry, type Opening, type Decoration, type StudioAction } from "@/lib/studio";
import StudioDetails from "./StudioDetails.vue";
import StyleForm from "./StyleForm.vue";
import MaterialDialog from "./MaterialDialog.vue";
import type { Character, ShelfResource } from "@/types";

const props = defineProps<{
  draft: Draft; cover: string; busy: boolean; dirty: boolean; saving: boolean;
  characters: Character[]; resources: ShelfResource[]; flush: () => Promise<boolean>;
}>();
const emit = defineEmits<{
  back: []; save: []; bookSaved: [message: string];
  action: [kind: StudioAction, file?: File];
}>();
const body = props.draft.body;
const tabs = [
  { id: "entries", label: "设定" },
  { id: "openings", label: "开场" },
  { id: "styles", label: "美化" },
] as const;
type Tab = (typeof tabs)[number]["id"];
type Item = Entry | Opening | Decoration;
const tab = ref<Tab>("entries");
const mode = ref<"write" | "read" | "details">("write");
const index = ref(0);
const query = ref("");
const hint = ref("");
const settings = ref(false);
const exporting = ref(false);
const hideOutline = ref(false);
const drawer = ref(false);
const materials = ref<"entries" | "openings" | "save">();
const editor = ref<InstanceType<typeof CardTextEditor>>();
const characterName = computed(() => body.characterName.trim());
const separateNames = computed(() => !!characterName.value && characterName.value !== body.name.trim());
const compatibleDownload = ref(false);
const title = ref<HTMLInputElement>();
const main = ref<HTMLElement>();
const tabLabel = computed(() => tabs.find(t => t.id === tab.value)!.label);
const items = computed<Item[]>(() => body[tab.value]);
const active = computed<Item | undefined>(() => items.value[index.value]);
const entry = computed(() => tab.value === "entries" ? body.entries[index.value] : undefined);
const fixed = computed(() => !!entry.value && builtIn(entry.value));
const folders = computed(() => [...new Set(body.entries.map(e => e.folder).filter(Boolean))]);
const readable = computed(() => body.entries.filter(e => e.enabled));
const always = computed(() => readable.value.filter(e => e.constant).map(e => e.text).join("\n"));
function itemTitle(item: Item, label: string) {
  if (item.title.trim()) return item.title;
  if ("text" in item && item.text.trim()) return item.text.trim().slice(0, 32);
  return "未命名" + label;
}
const results = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase();
  const groups = needle ? tabs : tabs.filter(t => t.id === tab.value);
  return groups.flatMap(t => body[t.id].map((item: Item, i: number) => {
    const text = "text" in item ? item.text : item.tag + "\n" + item.example;
    const folder = "folder" in item ? item.folder : "";
    const match = needle ? text.toLocaleLowerCase().indexOf(needle) : -1;
    const heading = folder && folder !== body.entries[i-1]?.folder ? folder : "";
    return { item, i, tab: t.id, label: t.label, heading, match, text,
      show: !needle || match >= 0 || (item.title + " " + folder).toLocaleLowerCase().includes(needle) };
  }).filter(hit => hit.show));
});

function select(section: Tab, i = 0, match = -1) {
  mode.value = "write";
  tab.value = section;
  index.value = Math.max(0, i);
  hint.value = "";
  settings.value = false;
  drawer.value = false;
  if (main.value) main.value.scrollTop = 0;
  if (match >= 0) void nextTick(() => editor.value?.focusRange(match, query.value.trim().length));
}

function add() {
  query.value = "";
  if (tab.value === "entries") {
    const next = newEntry();
    next.folder = entry.value?.folder || "";
    body.entries.push(next);
  } else if (tab.value === "openings") body.openings.push({ title: "", text: "" });
  else body.styles.push(newStyle());
  select(tab.value, items.value.length - 1);
  void nextTick(() => title.value?.select());
}

function insertMaterial(entries: Entry[], openings: Opening[]) {
  const firstEntry = body.entries.length;
  const firstOpening = body.openings.length;
  body.entries = body.entries.concat(entries);
  body.openings = body.openings.concat(openings);
  materials.value = undefined;
  query.value = "";
  if (entries.length) select("entries", firstEntry);
  else select("openings", firstOpening);
  hint.value = [entries.length && entries.length + " 条设定", openings.length && openings.length + " 条备用开场"].filter(Boolean).join("、") + "已导入";
}

function insertFormat(text: string) {
  body.entries.push(newEntry("回复格式 · " + active.value?.title, text));
  query.value = "";
  select("entries", body.entries.length - 1);
}

function duplicate() {
  const item = active.value;
  if (!item) return;
  const copy: Item = JSON.parse(JSON.stringify(item));
  copy.title = (item.title || tabLabel.value) + " · 副本";
  if ("origin" in copy) copy.origin = "";
  items.value.splice(index.value + 1, 0, copy);
  select(tab.value, index.value + 1);
}

function remove() {
  if (!active.value || fixed.value || (tab.value === "openings" && items.value.length === 1)) return;
  if (!window.confirm("删除「" + (active.value.title || tabLabel.value) + "」？草稿将自动保存这次删除。")) return;
  items.value.splice(index.value, 1);
  select(tab.value, Math.min(index.value, items.value.length - 1));
}

let dragged = -1;
function move(from: number, to: number) {
  if (from < 0 || from >= items.value.length || to < 0 || to >= items.value.length || from === to) return;
  const [item] = items.value.splice(from, 1);
  items.value.splice(to, 0, item);
  select(tab.value, to);
}

function split() {
  if (!entry.value) return;
  const part = editor.value?.splitAtCursor();
  if (!part) { hint.value = "先选中一段文字，或把光标放在正文中间，再点拆分。"; return; }
  entry.value.text = part.rest;
  const next = newEntry("", part.extracted);
  next.folder = entry.value.folder;
  next.enabled = entry.value.enabled;
  body.entries.splice(index.value + 1, 0, next);
  select(tab.value, index.value + 1);
  void nextTick(() => title.value?.focus());
}

function merge() {
  const prev = body.entries[index.value - 1];
  if (!prev || !entry.value || builtIn(prev) || fixed.value) return;
  if (!window.confirm("并入上一条「" + (prev.title || "未命名设定") + "」？合并后使用上一条的标题和触发条件。")) return;
  prev.text += "\n\n" + entry.value.text;
  body.entries.splice(index.value, 1);
  select(tab.value, index.value - 1);
}

function output(kind: "collect" | "json" | "png" | "preview") {
  exporting.value = false;
  if (!body.name.trim()) {
    mode.value = "details";
    hint.value = "请先填写作品名称。";
    if (main.value) main.value.scrollTop = 0;
    return;
  }
  if ((kind === "png" || kind === "json") && separateNames.value && compatibleDownload.value) {
    emit("action", kind === "png" ? "st-png" : "st-json");
  } else {
    emit("action", kind);
  }
}

function openPage(page: "read" | "details") {
  mode.value = mode.value === page ? "write" : page;
  hint.value = "";
  drawer.value = false;
  if (main.value) main.value.scrollTop = 0;
}
</script>

<template>
  <header class="flex min-h-[66px] shrink-0 flex-wrap items-center gap-2 border-b border-shelf-line px-4 py-3 sm:px-6">
    <ShelfIconButton label="返回草稿" :icon="ArrowLeft" :disabled="busy" @click="emit('back')" />
    <label class="flex min-w-32 max-w-[320px] flex-1 items-center gap-2 rounded-md border border-shelf-line bg-shelf-surface px-2 py-1 focus-within:border-amber-200/45">
      <span class="shrink-0 text-xs text-shelf-muted">作品名称</span>
      <input v-model="body.name" aria-label="作品名称" class="min-w-0 flex-1 truncate bg-transparent text-base font-semibold outline-none" placeholder="未命名作品">
    </label>
    <button type="button" class="flex shrink-0 items-center gap-1 p-1 text-[11px] text-shelf-muted hover:text-shelf-text-soft" title="保存草稿 (Ctrl+S)" :disabled="busy || saving" @click="emit('save')">
      <Check v-if="!dirty && !saving" :size="13" class="text-shelf-success" />{{ saving ? "保存中" : dirty ? "保存" : "已保存" }}
    </button>
    <div class="ml-auto flex items-center gap-2 max-sm:w-full">
      <ShelfIconButton :icon="ListTree" label="打开目录" class="min-[801px]:hidden" @click="drawer = true" />
      <ShelfButton :icon="BookOpen" variant="quiet" :class="mode === 'read' && '!text-amber-200'" @click="openPage('read')">{{ mode === "read" ? "写作" : "通读" }}</ShelfButton>
      <ShelfButton :icon="QrCode" :disabled="busy" class="max-sm:ml-auto" @click="output('preview')">试玩</ShelfButton>
      <PopoverRoot v-model:open="exporting">
        <PopoverTrigger as-child><ShelfButton :disabled="busy" class="!border-amber-200/30 !bg-amber-200 !text-shelf-canvas hover:!bg-amber-100">导出 <ChevronDown :size="14" /></ShelfButton></PopoverTrigger>
        <PopoverPortal>
          <PopoverContent align="end" :side-offset="8" class="z-[60] flex w-60 flex-col gap-1 rounded-xl border border-shelf-line-strong bg-shelf-surface p-2 shadow-shelf-dialog">
            <ShelfButton class="justify-start" variant="quiet" :icon="LibraryBig" @click="output('collect')">收藏到书架</ShelfButton>
            <label v-if="separateNames" class="flex cursor-pointer items-start gap-2 border-t border-shelf-line px-3 pt-3 pb-1 text-xs leading-5">
              <input v-model="compatibleDownload" type="checkbox" class="mt-1 accent-amber-200">
              <span>下载 ST 兼容版
                <span class="block text-[11px] text-shelf-muted">若客户端不支持昵称，勾选后卡内仅用角色名，文件名仍用作品名称。</span>
              </span>
            </label>
            <ShelfButton class="justify-start" variant="quiet" :icon="Download" @click="output('json')">导出 JSON</ShelfButton>
            <ShelfButton class="justify-start" variant="quiet" :icon="Download" :disabled="!cover" @click="output('png')">导出 PNG{{ !cover ? " · 需要封面" : "" }}</ShelfButton>
            <p class="border-t border-shelf-line px-3 py-2 text-[11px] leading-5 text-shelf-muted">试玩和收藏{{ cover ? "使用带封面的 PNG" : "使用无封面的 JSON" }}。分组和开场标题只保存在草稿中。</p>
          </PopoverContent>
        </PopoverPortal>
      </PopoverRoot>
    </div>
  </header>
  <div class="relative flex min-h-0 flex-1">
    <button v-if="drawer" class="absolute inset-0 z-10 bg-black/70 min-[801px]:hidden" aria-label="关闭目录" @click="drawer = false" />
    <aside class="min-h-0 w-[clamp(244px,23vw,318px)] shrink-0 flex-col border-r border-shelf-line bg-shelf-rail max-[800px]:absolute max-[800px]:inset-y-0 max-[800px]:left-0 max-[800px]:z-20 max-[800px]:w-[min(310px,94%)]"
      :class="[hideOutline ? 'min-[801px]:hidden' : 'min-[801px]:flex', drawer ? 'max-[800px]:flex' : 'max-[800px]:hidden']">
      <div class="flex items-center gap-1 px-3 pt-4">
        <button class="flex min-w-0 flex-1 items-center gap-3 rounded-lg p-2 text-left hover:bg-shelf-surface" :class="mode === 'details' && 'bg-shelf-soft'" @click="openPage('details')">
          <img v-if="cover" :src="cover" alt="" class="h-12 w-9 shrink-0 rounded object-cover">
          <span v-else class="grid h-12 w-9 shrink-0 place-items-center rounded border border-dashed border-shelf-line-strong text-shelf-muted"><Settings2 :size="16" /></span>
          <span class="min-w-0"><span class="block text-sm font-medium">卡片资料</span><span class="mt-1 block truncate text-[11px] text-shelf-muted">{{ body.creator || "角色名、封面与作者" }}</span></span>
        </button>
        <ShelfIconButton class="max-[800px]:hidden" :size="15" :icon="PanelLeftClose" label="收起目录" @click="hideOutline = true" />
        <ShelfIconButton class="min-[801px]:hidden" :icon="X" label="关闭目录" @click="drawer = false" />
      </div>
      <label class="mx-4 my-4 flex items-center gap-2 rounded-lg border border-shelf-line bg-shelf-surface px-3 py-2 text-shelf-muted">
        <Search :size="14" /><input v-model="query" type="search" class="min-w-0 flex-1 bg-transparent text-xs outline-none" aria-label="搜索全文" placeholder="搜索全文">
      </label>
      <nav class="mx-4 mb-3 grid grid-cols-3 gap-1 rounded-lg bg-shelf-surface p-1" aria-label="创作内容">
        <button v-for="t in tabs" :key="t.id" class="rounded-md py-2 text-xs" :aria-pressed="tab === t.id && !query" :class="tab === t.id && !query ? 'bg-shelf-soft text-amber-200' : 'text-shelf-muted hover:text-shelf-text'" @click="query = ''; select(t.id); drawer = true">{{ t.label }} <span class="text-[10px] opacity-70">{{ body[t.id].length }}</span></button>
      </nav>
      <div class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto px-3">
        <template v-for="hit in results" :key="hit.tab + hit.i">
          <p v-if="hit.heading && !query" class="mt-3 flex items-center gap-2 px-3 py-2 text-xs text-shelf-muted"><Folder :size="13" /><span class="truncate">{{ hit.heading }}</span></p>
          <button type="button" class="group mb-1 flex w-full items-center gap-2 rounded-lg px-2.5 py-3 text-left text-[13px] hover:bg-shelf-surface"
            :class="tab === hit.tab && index === hit.i && mode === 'write' ? 'bg-amber-200/10 text-amber-100' : 'text-shelf-text-soft'"
            :draggable="!query" @dragstart="dragged = hit.i" @dragend="dragged = -1" @dragover.prevent @drop.prevent="move(dragged, hit.i)"
            @click="select(hit.tab, hit.i, hit.match)">
            <Circle v-if="'enabled' in hit.item" :size="7" :class="hit.item.enabled ? 'fill-current text-shelf-success' : 'text-shelf-quiet'" />
            <span v-else class="text-[10px] text-shelf-muted">{{ hit.i === 0 ? "主" : hit.i + 1 }}</span>
            <span class="min-w-0 flex-1">
              <span class="block truncate" :class="'enabled' in hit.item && !hit.item.enabled && 'opacity-50'">{{ query ? hit.label + ' · ' : '' }}{{ itemTitle(hit.item, hit.label) }}</span>
              <span v-if="hit.match >= 0" class="mt-1 block truncate text-xs text-shelf-muted">{{ hit.text.slice(Math.max(0, hit.match - 8), hit.match + 32) }}</span>
            </span>
            <GripVertical v-if="!query" class="text-shelf-quiet opacity-0 group-hover:opacity-100" :size="14" />
          </button>
        </template>
        <p v-if="query && !results.length" class="p-3 text-xs text-shelf-muted">没有匹配的内容</p>
        <ShelfButton v-if="!query" :icon="Plus" class="mt-1 w-full border-dashed" @click="add()">新增{{ tabLabel }}</ShelfButton>
      </div>
      <div v-if="tab !== 'styles'" class="mt-2 grid gap-1 px-3">
        <ShelfButton :icon="Import" :disabled="busy" @click="materials = tab === 'openings' ? 'openings' : 'entries'">从素材库导入</ShelfButton>
        <ShelfButton v-if="tab === 'entries' && body.entries.length" variant="quiet" :icon="BookPlus" :disabled="busy" @click="materials = 'save'">另存为独立世界书</ShelfButton>
      </div>
      <div class="mt-3 border-t border-shelf-line px-5 py-4 text-[11px] text-shelf-muted" title="按中文每字约 1 token，英文每 4 字符约 1 token 粗估。未计算模板、预设或聊天历史。">常驻设定 · {{ always.length.toLocaleString() }} 字符<br><span class="mt-1 block text-shelf-text-soft">约 {{ estimate(always).toLocaleString() }} tokens</span></div>
    </aside>

    <div class="flex min-w-0 flex-1 flex-col">
      <div class="flex min-h-12 flex-wrap items-center gap-1 border-b border-shelf-line px-3 py-1 text-xs text-shelf-muted sm:px-5">
        <ShelfIconButton v-if="hideOutline" class="max-[800px]:hidden" :icon="ListTree" label="展开目录" @click="hideOutline = false" />
        <template v-if="mode !== 'write'">
          <ShelfButton :icon="ArrowLeft" variant="quiet" @click="mode = 'write'; hint = ''">返回写作</ShelfButton>
        </template>
        <template v-else>
          <span class="mr-auto pl-1">{{ tabLabel }}{{ items.length ? " · " + (index + 1) + " / " + items.length : "" }}</span>
          <template v-if="active">
            <ShelfIconButton v-if="entry" :icon="Scissors" :size="15" label="从光标或选区拆分设定" @click="split" />
            <ShelfIconButton v-if="entry && index > 0 && !fixed && !builtIn(body.entries[index-1])" :icon="Merge" :size="15" label="合并到上一条" @click="merge" />
            <ShelfIconButton :icon="ArrowUp" :size="15" label="上移" :disabled="index === 0" @click="move(index, index-1)" />
            <ShelfIconButton :icon="ArrowDown" :size="15" label="下移" :disabled="index === items.length-1" @click="move(index, index+1)" />
            <ShelfIconButton :icon="Copy" :size="15" label="复制此条" @click="duplicate" />
            <ShelfIconButton :icon="Trash2" :size="15" label="删除此条" :disabled="fixed || (tab === 'openings' && items.length === 1)" @click="remove" />
          </template>
          <ShelfIconButton v-if="active" :icon="Plus" :size="16" :label="'新增' + tabLabel" :class="!hideOutline && 'min-[801px]:hidden'" @click="add()" />
        </template>
      </div>
      <p v-if="hint && !(mode === 'details' && body.name.trim())" role="status" class="px-6 pt-3 text-xs text-amber-200">{{ hint }}</p>
      <div ref="main" class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto">
        <div class="mx-auto flex h-full min-h-[340px] max-w-[880px] flex-col px-5 py-6 sm:px-10 sm:pt-10 lg:px-14">
          <StudioDetails v-if="mode === 'details'" :body="body" :copied="draft.copied" :cover="cover" :busy="busy" class="w-full pb-10" @cover="emit('action', 'cover', $event)" />
          <article v-else-if="mode === 'read'" class="pb-16">
            <h2 class="break-words text-2xl font-semibold">{{ body.name || "未命名作品" }}</h2>
            <p class="mt-3 border-b border-shelf-line pb-6 text-xs leading-6 text-shelf-muted">按目录顺序通读 {{ readable.length }} 条已开启设定。关键词条目按需生效，实际发送内容以 Player 为准。</p>
            <section v-for="e in readable" :key="body.entries.indexOf(e)" class="mt-8">
              <button class="text-left text-base font-medium text-amber-100 hover:underline" @click="select('entries', body.entries.indexOf(e))">{{ e.title || "未命名设定" }} <span v-if="!e.constant" class="text-xs text-shelf-muted">· 关键词 {{ e.keys.join("、") }}</span></button>
              <p class="mt-3 whitespace-pre-wrap break-words text-base leading-8 text-shelf-text-soft">{{ e.text }}</p>
            </section>
            <section v-for="(o, i) in body.openings" :key="'o'+i" class="mt-9 border-t border-shelf-line pt-7">
              <button class="text-base text-amber-100 hover:underline" @click="select('openings', i)">{{ i ? "备用开场 " + i : "默认开场" }}{{ o.title ? " · " + o.title : "" }}</button>
              <p class="mt-3 whitespace-pre-wrap break-words text-base leading-8 text-shelf-text-soft">{{ o.text || "还没有写下开场" }}</p>
            </section>
          </article>
          <template v-else-if="active">
            <div class="mb-4 flex flex-wrap items-center gap-3 text-xs text-shelf-muted">
              <template v-if="'enabled' in active && !fixed">
                <label class="flex cursor-pointer items-center gap-2">
                  <SwitchRoot v-model="active.enabled" aria-label="启用此条" class="flex h-[18px] w-8 items-center rounded-full bg-shelf-line-strong transition data-[state=checked]:bg-shelf-success">
                    <SwitchThumb class="block size-3.5 translate-x-0.5 rounded-full bg-white transition-transform data-[state=checked]:translate-x-[16px]" />
                  </SwitchRoot>
                  {{ active.enabled ? "已开启" : "已关闭" }}
                </label>
                <button v-if="entry" class="flex min-w-0 items-center gap-1.5 hover:text-shelf-text" :aria-expanded="settings" @click="settings = !settings">
                  <Settings2 :size="13" />{{ entry.constant ? "常驻" : "关键词" }}<span v-if="entry.folder" class="max-w-32 truncate"> · {{ entry.folder }}</span><ChevronDown :size="13" />
                </button>
              </template>
              <span v-else-if="fixed">原卡固定字段 · 保留原位置</span>
              <span v-else-if="index === 0">默认开场</span>
              <button v-else class="text-amber-200 hover:underline" @click="move(index, 0)">设为默认开场</button>
              <span v-if="'text' in active" class="ml-auto">{{ active.text.length.toLocaleString() }} 字符</span>
            </div>
            <div v-if="settings && entry && !fixed" class="mb-5 grid gap-3 rounded-xl border border-shelf-line p-4 sm:grid-cols-2">
              <label class="studio-label">分组<input v-model="entry.folder" list="draft-folders" class="studio-input" placeholder="输入或选择分组名"><datalist id="draft-folders"><option v-for="name in folders" :key="name" :value="name" /></datalist></label>
              <label class="studio-label">触发方式<select v-model="entry.constant" class="studio-input"><option :value="true">常驻</option><option :value="false">关键词触发</option></select></label>
              <label v-if="!entry.constant" class="studio-label sm:col-span-2">关键词
                <input :value="entry.keys.join('，')" placeholder="用逗号分隔" class="studio-input" @change="entry.keys = ($event.target as HTMLInputElement).value.split(/[,，]/).map(s => s.trim()).filter(Boolean)">
              </label>
              <p v-if="entry.origin || entry.rules" class="text-xs leading-5 text-shelf-muted sm:col-span-2">保留来源条目的高级触发条件和插入优先级。改名可能影响脚本引用。</p>
            </div>
            <input id="edit-field-label" ref="title" v-model="active.title" :aria-label="tabLabel + '标题'" :readonly="fixed" :placeholder="'未命名' + tabLabel" class="mb-3 w-full shrink-0 border-0 bg-transparent text-2xl font-semibold leading-relaxed tracking-tight outline-none placeholder:text-shelf-quiet">
            <CardTextEditor v-if="'text' in active" :key="tab + index" ref="editor" v-model="active.text" original="" :compare="false" :disabled="false" writing
              :hint="entry ? '写下人物、关系或故事的规则…' : '写下相遇的第一幕…'"
              class="!rounded-none !border-0 !bg-transparent">
              <template #after-placeholders>
                <ArrowRight :size="13" class="shrink-0 text-shelf-muted" />
                <label class="flex h-8 min-w-0 max-w-44 flex-1 items-center gap-1 rounded-md border border-shelf-line px-2 focus-within:border-amber-200/45">
                  <input v-model="body.characterName" aria-label="角色名" :placeholder="body.name.trim() ? '默认同作品名' : '填写角色名'"
                    :title="characterName || '留空时使用作品名称'"
                    class="min-w-0 flex-1 truncate bg-transparent text-xs text-amber-200 outline-none placeholder:text-shelf-muted">
                  <Pencil :size="12" class="hidden shrink-0 text-shelf-muted sm:block" />
                </label>
              </template>
            </CardTextEditor>
            <StyleForm v-else class="pb-10" :rule="active" @add-format="insertFormat" />
          </template>
          <div v-else class="my-auto space-y-4 text-center">
            <Sparkles v-if="tab === 'styles'" :size="28" class="mx-auto text-amber-200" />
            <h2 class="text-lg font-medium">{{ tab === "styles" ? "让状态文字有自己的样式" : "写下第一条设定" }}</h2>
            <p v-if="tab === 'styles'" class="mx-auto max-w-md text-sm leading-7 text-shelf-muted">给一段带标签的回复添加信息面板、彩色标签或折叠效果。{{ draft.copied && (body.remix?.parts.regex ?? true) ? "原卡正则会原样保留，这里只列出新增规则。" : "" }}</p>
            <ShelfButton :icon="Plus" @click="add()">新增{{ tabLabel }}</ShelfButton>
          </div>
        </div>
      </div>
    </div>
  </div>
  <MaterialDialog v-if="materials" :mode="materials" :draft="draft" :index="index" :characters="characters" :resources="resources" :flush="flush"
    @close="materials = undefined" @insert="insertMaterial" @saved="materials = undefined; emit('bookSaved', $event)" />
</template>
