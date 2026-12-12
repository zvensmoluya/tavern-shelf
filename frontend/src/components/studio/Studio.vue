<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { ArrowUpRight, BookOpenText, Feather, FilePlus2, LoaderCircle, Search, Trash2 } from "@lucide/vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import ShelfIconButton from "@/components/ui/ShelfIconButton.vue";
import StudioEditor from "./StudioEditor.vue";
import { drafts, type Draft, type DraftInfo } from "@/lib/studio";
import type { Character, ShelfResource, TransferTarget } from "@/types";

const props = defineProps<{ initialDraft: string; characters: Character[]; resources: ShelfResource[] }>();
const emit = defineEmits<{ notify: [message: string, error?: boolean]; collected: []; preview: [target: TransferTarget] }>();
const list = ref<DraftInfo[]>([]);
const draft = ref<Draft>();
const search = ref("");
const error = ref("");
const saveError = ref("");
const busy = ref(false);
const saving = ref(false);
const dirty = ref(false);
const cover = ref("");
const matches = computed(() => list.value.filter(item => (item.name || "未命名角色").toLowerCase().includes(search.value.trim().toLowerCase())));
let pending: Promise<boolean> | undefined;
let timer: ReturnType<typeof setTimeout>;
let changes = 0;
let stopWatching: (() => void) | undefined;

function message(e: unknown) {
  return e instanceof Error ? e.message : "操作失败，请重试";
}

async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try { await action(); }
  catch (e) { error.value = message(e); }
  finally { busy.value = false; }
}

function load() {
  return run(async () => { list.value = await drafts.list(); });
}

function open(id?: string) {
  return run(async () => {
    const d = id ? await drafts.get(id) : await drafts.create();
    draft.value = d;
    cover.value = d.hasCover ? drafts.cover(d) : "";
    stopWatching = watch(draft.value.body, () => {
      changes++;
      dirty.value = true;
      clearTimeout(timer);
      timer = setTimeout(() => { if (!busy.value) void flush(); }, 700);
    }, { flush: "sync" });
  });
}

// Serialize writes. A response only acknowledges the exact change it sent.
async function persist() {
  saving.value = true;
  saveError.value = "";
  try {
    while (dirty.value && draft.value) {
      const version = changes;
      const updated = await drafts.save(draft.value);
      Object.assign(draft.value, updated);
      dirty.value = changes !== version;
    }
    return true;
  } catch (e) {
    saveError.value = message(e);
    return false;
  } finally { saving.value = false; }
}

function flush() {
  clearTimeout(timer);
  pending ??= persist().finally(() => { pending = undefined; });
  return pending;
}

async function leave() {
  if (busy.value) return false;
  if (draft.value) {
    if (!await flush() && !window.confirm("本次修改保存失败。放弃未保存的文字并离开？")) return false;
    stopWatching?.();
    clearTimeout(timer);
    draft.value = undefined;
    dirty.value = false;
    saveError.value = "";
    error.value = "";
    search.value = "";
    await load();
  }
  return true;
}
defineExpose({ leave });

function remove(item: DraftInfo) {
  if (!window.confirm("永久删除草稿「" + (item.name || "未命名角色") + "」？已收藏的角色卡不会受影响。")) return;
  void run(async () => {
    await drafts.remove(item);
    list.value = list.value.filter(d => d.id !== item.id);
  });
}

function action(kind: "preview" | "collect" | "png" | "json" | "cover", file?: File) {
  void run(async () => {
    const d = draft.value;
    if (!d || !await flush()) return;
    if (kind === "cover") {
      if (file && file.size > 64 * 1024 * 1024) throw new Error("封面超过 64 MiB");
      const updated = await drafts.setCover(d, await file?.arrayBuffer());
      Object.assign(d, updated);
      cover.value = updated.hasCover ? drafts.cover(updated) : "";
      return;
    }
    if (!d.name.trim()) throw new Error("请先填写角色名");
    if (kind === "preview") {
      emit("preview", { kind: "character", id: d.id, draftRevision: d.revision, name: d.name });
    } else if (kind === "collect") {
      const result = await drafts.collect(d);
      emit("collected");
      emit("notify", result.duplicate ? "这份成品已在书架上" : "已将「" + result.name + "」收录到书架");
    } else await drafts.download(d, kind);
  }).finally(() => {
    // Resume changes typed while a cover or an export was in flight.
    if (!busy.value && dirty.value && !saveError.value) void flush();
  });
}

function keydown(event: KeyboardEvent) {
  if (draft.value && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
    event.preventDefault();
    if (!busy.value) void flush();
  }
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || saving.value || (busy.value && draft.value)) event.preventDefault();
}
function onVisibility() {
  if (document.hidden && dirty.value && !busy.value) void flush();
}
onMounted(() => {
  if (props.initialDraft) void open(props.initialDraft);
  else void load();
  window.addEventListener("keydown", keydown);
  window.addEventListener("beforeunload", beforeUnload);
  document.addEventListener("visibilitychange", onVisibility);
});
onBeforeUnmount(() => {
  stopWatching?.();
  clearTimeout(timer);
  window.removeEventListener("keydown", keydown);
  window.removeEventListener("beforeunload", beforeUnload);
  document.removeEventListener("visibilitychange", onVisibility);
});
</script>

<template>
  <main class="flex h-dvh min-w-0 flex-col max-[610px]:pb-16" @dragover.prevent @drop.prevent>
    <div v-if="error || saveError" role="alert" class="flex flex-wrap items-center gap-2 border-b border-red-300/20 bg-red-400/10 px-5 py-2 text-xs text-red-200">
      {{ saveError || error }}
      <ShelfButton v-if="saveError" @click="flush">重试保存</ShelfButton>
      <ShelfButton v-else-if="!draft" @click="load">返回草稿</ShelfButton>
      <ShelfButton v-else @click="error = ''">关闭</ShelfButton>
    </div>
    <StudioEditor v-if="draft" :draft="draft" :cover="cover" :busy="busy" :saving="saving" :dirty="dirty"
      :characters="characters" :resources="resources" :flush="flush" @book-saved="emit('collected'); emit('notify', $event)"
      @back="leave" @save="flush" @action="action" />
    <div v-else class="shelf-scrollbar min-h-0 flex-1 overflow-y-auto">
      <div class="mx-auto max-w-[1160px] px-6 pb-14 pt-12 sm:px-12 sm:pt-20">
        <header class="mb-9 flex flex-wrap items-end justify-between gap-5">
          <div>
            <p class="mb-3 flex items-center gap-2 text-xs text-amber-200/80"><Feather :size="16" /> Tavern Studio</p>
            <h1 class="text-3xl font-semibold tracking-tight">创作工作台</h1>
          </div>
          <ShelfButton v-if="list.length" class="!border-amber-200/30 !bg-amber-200 !text-shelf-canvas hover:!bg-amber-100" :icon="FilePlus2" :disabled="busy" @click="open()">新建角色卡</ShelfButton>
        </header>
        <div v-if="busy" class="grid h-44 place-items-center text-shelf-muted"><LoaderCircle class="animate-spin" aria-label="正在读取草稿" /></div>
        <div v-else-if="!list.length && !error" class="relative isolate flex min-h-[350px] flex-col justify-center overflow-hidden rounded-2xl border border-shelf-line bg-shelf-surface px-7 py-12 sm:px-14">
          <div aria-hidden="true" class="absolute -right-14 top-1/2 -z-10 flex aspect-[3/4] w-[38%] -translate-y-[42%] rotate-[14deg] flex-col items-center justify-center gap-5 rounded-2xl border border-amber-100/15 bg-gradient-to-br from-amber-200/10 to-transparent text-amber-100/40 shadow-[-22px_14px_0_#22252a,-23px_14px_0_#494641,-46px_28px_0_#1c1e22,-47px_28px_0_#333537] max-sm:hidden">
            <Feather :size="76" :stroke-width=".8" /><span class="h-px w-2/5 bg-amber-100/20" />
          </div>
          <h2 class="mb-3 text-xl font-medium sm:text-2xl">从一句开场白开始</h2>
          <p class="max-w-[365px] text-sm leading-7 text-shelf-muted sm:max-w-[52%]">写下人物和故事，随时用 Player 试玩。也可以在角色详情的「更多操作」中选择「基于此卡二创」。</p>
          <ShelfButton class="mt-7 self-start !border-amber-200/30 !bg-amber-200 !text-shelf-canvas hover:!bg-amber-100" :icon="FilePlus2" @click="open()">新建角色卡</ShelfButton>
        </div>
        <template v-else-if="list.length">
          <div class="mb-3 flex items-center justify-between gap-3">
            <h2 class="shrink-0 text-sm text-shelf-text-soft">本地草稿 <span class="ml-1 text-shelf-muted">{{ list.length }}</span></h2>
            <label class="flex min-w-0 items-center gap-2 rounded-lg border border-shelf-line px-3 py-2 text-shelf-muted focus-within:border-shelf-line-strong"><Search :size="15" /><input v-model="search" type="search" aria-label="搜索草稿" placeholder="搜索草稿" class="min-w-0 bg-transparent text-xs outline-none"></label>
          </div>
          <article v-for="item in matches" :key="item.id" class="group flex items-center gap-3 border-b border-shelf-line py-3">
            <button class="flex min-w-0 flex-1 items-center gap-4 text-left" @click="open(item.id)">
              <img v-if="item.hasCover" :src="drafts.cover(item)" alt="" loading="lazy" class="h-16 w-12 shrink-0 rounded-md object-cover">
              <span v-else class="grid h-16 w-12 shrink-0 place-items-center rounded-md border border-shelf-line bg-shelf-surface text-amber-100/60"><BookOpenText :size="21" :stroke-width="1.4" /></span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[15px] font-medium group-hover:text-amber-200">{{ item.name || "未命名角色" }}</span>
                <span class="mt-1.5 block text-xs text-shelf-muted">{{ item.copied ? "二创 · " : "" }}{{ new Date(item.updated).toLocaleString() }}</span>
              </span>
              <ArrowUpRight :size="17" class="text-shelf-muted group-hover:text-amber-200" />
            </button>
            <ShelfIconButton :icon="Trash2" label="删除草稿" :size="15" class="border-transparent bg-transparent hover:text-shelf-danger" @click="remove(item)" />
          </article>
          <p v-if="!matches.length" class="py-10 text-sm text-shelf-muted">没有匹配的草稿</p>
        </template>
        <p class="mt-6 text-xs leading-6 text-shelf-muted">草稿在本机自动保存，独立于书架和 Library 备份。请及时导出或收藏成品。</p>
      </div>
    </div>
  </main>
</template>
