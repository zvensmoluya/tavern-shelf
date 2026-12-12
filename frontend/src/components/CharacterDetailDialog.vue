<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  Braces,
  CalendarClock,
  Check,
  CodeXml,
  Copy,
  Download,
  FileCode2,
  FileText,
  Fingerprint,
  FolderHeart,
  PackageOpen,
  QrCode,
  Save,
  Sparkles,
  Star,
  Trash2,
  UserRound,
  X,
} from "@lucide/vue";
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from "reka-ui";
import CharacterBookPanel from "@/components/CharacterBookPanel.vue";
import CharacterCover from "@/components/CharacterCover.vue";
import RelatedCharacters from "@/components/RelatedCharacters.vue";
import StructuredDescription from "@/components/StructuredDescription.vue";
import ContentSection from "@/components/ui/ContentSection.vue";
import ExpandableText from "@/components/ui/ExpandableText.vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import ShelfDisclosure from "@/components/ui/ShelfDisclosure.vue";
import ShelfIconButton from "@/components/ui/ShelfIconButton.vue";
import { characterTone, formatCardDate, formatImported, formatSize, manifestOf } from "@/lib/format";
import { api } from "@/lib/api";
import type { Character, CharacterOrganization, Collection, RegexScript } from "@/types";

const props = defineProps<{ open: boolean; matchingIds: string[]; characters: Character[]; character: Character | null; collections: Collection[]; deleting: boolean; savingOrganization: boolean }>();
const emit = defineEmits<{ select: [id: string]; changed: []; edit: []; copyDraft: []; bookSaved: [characterID: string, resourceID: string, duplicate: boolean]; "update:open": [open: boolean]; remove: [character: Character]; transfer: [character: Character]; organize: [organization: CharacterOrganization] }>();

const favorite = ref(false);
const note = ref("");
const collectionIDs = ref<string[]>([]);

watch(() => props.character?.id, () => {
  favorite.value = props.character?.favorite || false;
  note.value = props.character?.note || "";
  collectionIDs.value = [...(props.character?.collectionIds || [])];
}, { immediate: true });

const manifest = computed(() => props.character ? (props.character.personalManifest || manifestOf(props.character)) : null);
const namingBook = ref(false);
const bookTitle = ref("");
const savingBook = ref(false);
const bookError = ref("");
const review = ref<{ fields: string[]; token: string }>();
watch([() => props.character?.id, () => props.open], () => { namingBook.value = false; review.value = undefined; bookError.value = ""; });
function startBookCopy() {
  bookTitle.value = manifest.value?.characterBook?.name || `${props.character?.name}的世界书`;
  review.value = undefined; bookError.value = ""; namingBook.value = true;
}
async function copyBook() {
  const id = props.character?.id;
  if (!id || savingBook.value || !bookTitle.value.trim()) return;
  savingBook.value = true; bookError.value = "";
  try {
    const result = await api.copyWorldbook(id, bookTitle.value.trim(), review.value?.token);
    if ("review" in result) {
      if (props.character?.id === id && props.open) review.value = result.review;
    } else {
      emit("bookSaved", id, result.id, result.duplicate);
    }
  } catch (cause) {
    if (props.character?.id === id) bookError.value = cause instanceof Error ? cause.message : "另存失败";
  } finally { savingBook.value = false; }
}
const profile = computed(() => manifest.value?.character);
const greetings = computed(() => manifest.value?.greetings);
const overview = computed(() => {
  const current = manifest.value;
  if (!current) return [];
  return [
    [current.greetings.totalCount, "开场"],
    [current.characterBook?.entryCount || 0, "世界书条目"],
    [current.regexScripts.length, "Regex"],
    [current.extensions.length, "扩展"],
  ].filter(([count]) => Number(count) > 0) as Array<[number, string]>;
});

const placementNames: Record<number, string> = {
  0: "Markdown 显示",
  1: "用户输入",
  2: "AI 输出",
  3: "Slash Command",
  5: "World Info",
  6: "Reasoning",
};

function regexFlags(script: RegexScript): string[] {
  const flags: string[] = [];
  if (script.promptOnly) flags.push("仅 Prompt");
  if (script.markdownOnly) flags.push("仅 Markdown");
  if (script.runOnEdit) flags.push("编辑时运行");
  if (script.minDepth != null || script.maxDepth != null) flags.push(`深度 ${script.minDepth ?? "−∞"} – ${script.maxDepth ?? "+∞"}`);
  script.placement.forEach(value => flags.push(placementNames[value] || `位置 ${value}`));
  return flags;
}

function close(open: boolean) {
  emit("update:open", open);
}

function toggleCollection(id: string) {
  collectionIDs.value = collectionIDs.value.includes(id) ? collectionIDs.value.filter(value => value !== id) : [...collectionIDs.value, id];
}

function saveOrganization() {
  emit("organize", { favorite: favorite.value, note: note.value, collectionIds: collectionIDs.value });
}
</script>

<template>
  <DialogRoot :open="open" @update:open="close">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-40 bg-black/80 backdrop-blur-[5px]" />
      <DialogContent
        v-if="character && manifest && profile && greetings"
        class="fixed left-1/2 top-1/2 z-50 grid h-[min(850px,calc(100vh-24px))] w-[min(1240px,calc(100vw-24px))] -translate-x-1/2 -translate-y-1/2 grid-cols-[minmax(310px,41%)_minmax(0,1fr)] overflow-hidden rounded-xl border border-shelf-line-strong bg-shelf-surface shadow-shelf-dialog max-[610px]:block max-[610px]:h-screen max-[610px]:w-screen max-[610px]:rounded-none max-[610px]:border-0"
        :class="`tone-${characterTone(character.name)}`"
      >
        <DialogTitle class="sr-only">{{ character.name }}</DialogTitle>
        <DialogDescription class="sr-only">角色卡内容详情</DialogDescription>

        <DialogClose as-child>
          <ShelfIconButton :icon="X" label="关闭角色详情" :size="17" class="absolute right-4 top-4 z-20 border-white/15 bg-black/55 text-shelf-text-soft backdrop-blur-lg hover:bg-black/75" />
        </DialogClose>

        <div class="relative min-h-0 overflow-hidden bg-shelf-raised max-[610px]:h-[48vh]">
          <CharacterCover :src="character.avatarUrl" :name="character.name" class="text-8xl font-light" />
        </div>

        <div data-testid="detail-scroll" class="shelf-scrollbar min-h-0 min-w-0 overflow-x-hidden overflow-y-auto overscroll-contain max-[610px]:h-[52vh]">
          <article class="w-full max-w-[760px] px-11 pb-14 pt-12 max-[860px]:px-7 max-[860px]:pb-10 max-[610px]:px-5 max-[610px]:pt-7">
            <p class="mb-2.5 text-[10px] font-semibold uppercase tracking-[.13em] text-shelf-muted">{{ character.specVersion ? `Character Card ${character.specVersion}` : "Character Card" }}</p>
            <h2 class="text-[clamp(30px,3.3vw,48px)] font-semibold leading-none tracking-[-.045em]">{{ character.name }}</h2>
            <div class="mb-6 mt-3 flex flex-wrap items-center gap-2 text-[12px] text-shelf-muted">
              <span v-if="profile.nickname">昵称 {{ profile.nickname }}</span>
              <span v-if="character.creator" class="before:mr-2 before:text-shelf-quiet before:content-['·']">by {{ character.creator }}</span>
              <span v-if="profile.characterVersion" class="before:mr-2 before:text-shelf-quiet before:content-['·']">版本 {{ profile.characterVersion }}</span>
            </div>

            <RelatedCharacters :character="character" :characters="characters" :matching-ids="matchingIds" @edit="emit('edit')" @copy-draft="emit('copyDraft')" @select="emit('select', $event)" @changed="emit('changed')" />
            <div v-if="profile.tags?.length" class="mb-6 flex flex-wrap gap-1.5">
              <span v-for="tag in profile.tags" :key="tag" class="rounded-full border border-shelf-line px-2.5 py-1 text-[10px] text-shelf-muted">{{ tag }}</span>
            </div>

            <div class="mb-5 flex flex-wrap items-center gap-2">
              <a :href="`${character.sourceUrl}?download=1`" class="inline-flex h-9 items-center gap-2 rounded-lg border border-shelf-line px-3 text-[11px]"><Download :size="14" />下载原件</a>
              <ShelfButton :icon="QrCode" @click="emit('transfer', character)">传输</ShelfButton>
            </div>


            <div v-if="overview.length" class="mb-7 flex flex-wrap gap-x-6 gap-y-2">
              <div v-for="([count, label]) in overview" :key="label" class="flex items-baseline gap-1.5">
                <strong class="text-[17px] font-semibold text-shelf-text">{{ count }}</strong>
                <span class="text-[10px] text-shelf-muted">{{ label }}</span>
              </div>
            </div>

            <ContentSection v-if="manifest.warnings?.length" title="读取提示" meta="原始角色卡已保留">
              <p class="mb-3 text-[12px] leading-6 text-shelf-muted">部分内容无法完整展示，不影响保存或下载原始文件。是否能正常游玩由播放器判断。</p>
              <ShelfDisclosure title="查看读取提示">
                <ul class="shelf-scrollbar max-h-44 space-y-2 overflow-y-auto text-[11px] leading-5 text-shelf-muted">
                  <li v-for="(warning, index) in manifest.warnings" :key="index" class="break-words">{{ warning }}</li>
                </ul>
              </ShelfDisclosure>
            </ContentSection>

            <ContentSection title="这份原件的收藏信息" meta="仅保存在 Shelf，不改写角色卡">
              <div class="rounded-xl border border-shelf-line bg-white/[.018] p-4">
                <button type="button" class="mb-4 inline-flex items-center gap-2 rounded-lg border px-3 py-2 text-[11px] transition" :class="favorite ? 'border-amber-300/30 bg-amber-300/[.08] text-amber-200' : 'border-shelf-line text-shelf-muted hover:text-shelf-text-soft'" @click="favorite = !favorite">
                  <Star :size="15" :fill="favorite ? 'currentColor' : 'none'" aria-hidden="true" />{{ favorite ? "已收藏" : "加入收藏" }}
                </button>
                <div v-if="collections.length" class="mb-4">
                  <p class="mb-2 flex items-center gap-1.5 text-[10px] font-semibold text-shelf-muted"><FolderHeart :size="14" aria-hidden="true" />收藏夹</p>
                  <div class="flex flex-wrap gap-2">
                    <label v-for="collection in collections" :key="collection.id" class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-shelf-line px-2.5 py-2 text-[10px] text-shelf-muted transition hover:border-shelf-line-strong hover:text-shelf-text-soft">
                      <input type="checkbox" class="accent-amber-300" :checked="collectionIDs.includes(collection.id)" @change="toggleCollection(collection.id)">{{ collection.name }}
                    </label>
                  </div>
                </div>
                <label class="block text-[10px] font-semibold text-shelf-muted">私人备注
                  <textarea v-model="note" maxlength="20000" rows="4" placeholder="玩法提示、推荐模型、使用体验……" class="mt-2 block w-full resize-y rounded-lg border border-shelf-line bg-black/20 px-3 py-2.5 text-[11px] font-normal leading-5 text-shelf-text-soft outline-none placeholder:text-shelf-quiet focus:border-shelf-line-strong" />
                </label>
                <div class="mt-3 flex items-center justify-between gap-3">
                  <span class="text-[9px] text-shelf-quiet">{{ note.length }} / 20,000</span>
                  <ShelfButton :icon="Save" :disabled="savingOrganization" @click="saveOrganization">{{ savingOrganization ? "正在保存…" : "保存收藏信息" }}</ShelfButton>
                </div>
              </div>
            </ContentSection>

            <StructuredDescription v-if="profile.description" :text="profile.description" :character-name="character.name" />

            <ContentSection v-if="greetings.firstMessage || greetings.alternate.length || greetings.groupOnly.length" title="开场" :meta="`${greetings.totalCount} 个`">
              <ExpandableText v-if="greetings.firstMessage" :text="greetings.firstMessage" :limit="520" variant="opening" label="展开完整开场" />
              <div v-if="greetings.alternate.length || greetings.groupOnly.length" class="shelf-scrollbar mt-3 flex snap-x gap-3 overflow-x-auto pb-2">
                <article v-for="(message, index) in greetings.alternate" :key="`alt-${index}`" class="w-[310px] shrink-0 snap-start rounded-xl border border-shelf-line bg-white/[.018] p-4">
                  <p class="mb-2 text-[10px] font-semibold text-shelf-muted">Alternate {{ index + 1 }}</p>
                  <p class="line-clamp-8 whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-text-soft/90">{{ message }}</p>
                </article>
                <article v-for="(message, index) in greetings.groupOnly" :key="`group-${index}`" class="w-[310px] shrink-0 snap-start rounded-xl border border-shelf-line bg-white/[.018] p-4">
                  <p class="mb-2 text-[10px] font-semibold text-shelf-muted">群聊开场 {{ index + 1 }}</p>
                  <p class="line-clamp-8 whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-text-soft/90">{{ message }}</p>
                </article>
              </div>
            </ContentSection>

            <ContentSection v-if="manifest.characterBook" :title="manifest.characterBook.name || '内嵌世界书'" :meta="`${manifest.characterBook.entryCount} 条世界书`">
              <template #action><ShelfButton v-if="!namingBook" :icon="Copy" @click="startBookCopy">另存为独立世界书</ShelfButton></template>
              <form v-if="namingBook" class="mb-4 space-y-3 rounded-lg border border-shelf-line bg-shelf-raised p-4" @submit.prevent="copyBook">
                <label class="block text-xs text-shelf-muted">独立世界书名称
                  <input v-model="bookTitle" maxlength="120" required :disabled="savingBook" class="mt-2 block w-full rounded-md border border-shelf-line bg-shelf-surface p-2 text-shelf-text" @input="review = undefined; bookError = ''">
                </label>
                <p class="text-xs leading-5 text-shelf-muted">复制当前已保存的整本世界书。副本与角色卡分别保存。</p>
                <div v-if="review" role="status" class="text-xs leading-5 text-amber-200">
                  <p>以下设置会保留在原始数据中，播放器能否使用取决于其格式支持。</p>
                  <ul class="shelf-scrollbar mt-1 max-h-32 overflow-auto"><li v-for="key in review.fields" :key="key" class="break-all">{{ key }}</li></ul>
                </div>
                <p v-if="bookError" role="alert" class="text-xs text-shelf-danger">{{ bookError }}</p>
                <div class="flex flex-wrap gap-2">
                  <ShelfButton :icon="Save" :disabled="savingBook || !bookTitle.trim()" @click="copyBook">{{ savingBook ? "正在另存…" : review ? "保留这些设置并另存" : "保存到世界书" }}</ShelfButton>
                  <ShelfButton variant="quiet" :disabled="savingBook" @click="namingBook = false">取消</ShelfButton>
                </div>
              </form>
              <CharacterBookPanel :key="character.id" :book="manifest.characterBook" :character-name="character.name" />
            </ContentSection>

            <ContentSection v-if="profile.personality || profile.scenario" title="角色设定">
              <div class="grid grid-cols-2 gap-2.5 max-[760px]:grid-cols-1">
                <div v-if="profile.personality" class="rounded-lg border border-shelf-line bg-white/[.018] p-4">
                  <h4 class="mb-2.5 flex items-center gap-2 text-[11px] font-semibold text-shelf-text-soft"><UserRound :size="15" aria-hidden="true" />Personality</h4>
                  <p class="whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-muted">{{ profile.personality }}</p>
                </div>
                <div v-if="profile.scenario" class="rounded-lg border border-shelf-line bg-white/[.018] p-4">
                  <h4 class="mb-2.5 flex items-center gap-2 text-[11px] font-semibold text-shelf-text-soft"><Sparkles :size="15" aria-hidden="true" />Scenario</h4>
                  <p class="whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-muted">{{ profile.scenario }}</p>
                </div>
              </div>
            </ContentSection>

            <ContentSection v-if="profile.messageExample" title="对话示例">
              <ExpandableText :text="profile.messageExample" :limit="650" variant="prose" label="展开完整对话示例" />
            </ContentSection>

            <ContentSection v-if="manifest.regexScripts.length" title="Regex Scripts" :meta="`${manifest.regexScripts.length} 个`">
              <div class="grid gap-2">
                <ShelfDisclosure v-for="script in manifest.regexScripts" :key="script.name" :title="script.name" :meta="script.disabled ? '停用' : '启用'">
                  <template #leading><Braces :size="14" :class="script.disabled ? 'text-shelf-quiet' : 'text-shelf-success'" aria-hidden="true" /></template>
                  <div v-if="regexFlags(script).length" class="mb-2 flex flex-wrap gap-1.5"><span v-for="flag in regexFlags(script)" :key="flag" class="rounded border border-shelf-line px-2 py-0.5 text-[10px] text-shelf-muted">{{ flag }}</span></div>
                  <code v-if="script.findRegex" class="shelf-scrollbar block max-w-full overflow-x-auto rounded-md bg-shelf-canvas p-3 font-mono text-[11px] leading-6 text-shelf-text-soft">{{ script.findRegex }}</code>
                  <p v-if="script.replaceString" class="mt-2 whitespace-pre-wrap">替换为：{{ script.replaceString }}</p>
                </ShelfDisclosure>
              </div>
            </ContentSection>

            <ContentSection v-if="manifest.extensions.length || manifest.assets.length || manifest.interaction.hasHtml || manifest.interaction.hasJavaScript || manifest.interaction.hasInteractiveExtension" title="扩展与交互内容">
              <div class="flex flex-wrap gap-2">
                <span v-for="extension in manifest.extensions" :key="extension.name" class="inline-flex items-center gap-1.5 rounded-md bg-shelf-soft px-2.5 py-1.5 text-[10px] text-shelf-muted"><PackageOpen :size="13" aria-hidden="true" />{{ extension.name }} · {{ extension.kind }}</span>
                <span v-if="manifest.interaction.hasHtml" class="inline-flex items-center gap-1.5 rounded-md bg-red-400/10 px-2.5 py-1.5 text-[10px] text-red-200/85"><CodeXml :size="13" aria-hidden="true" />包含 HTML</span>
                <span v-if="manifest.interaction.hasJavaScript" class="inline-flex items-center gap-1.5 rounded-md bg-red-400/10 px-2.5 py-1.5 text-[10px] text-red-200/85"><FileCode2 :size="13" aria-hidden="true" />包含 JavaScript</span>
                <span v-if="manifest.interaction.hasInteractiveExtension" class="inline-flex items-center gap-1.5 rounded-md bg-red-400/10 px-2.5 py-1.5 text-[10px] text-red-200/85"><Sparkles :size="13" aria-hidden="true" />交互扩展</span>
                <span v-for="asset in manifest.assets" :key="`${asset.type}-${asset.name}`" class="inline-flex items-center gap-1.5 rounded-md bg-shelf-soft px-2.5 py-1.5 text-[10px] text-shelf-muted"><FileText :size="13" aria-hidden="true" />素材 · {{ asset.type || "other" }}{{ asset.name ? ` / ${asset.name}` : "" }}</span>
              </div>
            </ContentSection>

            <ContentSection v-if="profile.creatorNotes || Object.keys(profile.creatorNotesMultilingual || {}).length" title="创作者说明">
              <ExpandableText v-if="profile.creatorNotes" :text="profile.creatorNotes" :limit="520" variant="prose" label="展开完整创作者说明" />
              <div v-if="Object.keys(profile.creatorNotesMultilingual || {}).length" class="mt-3 grid gap-2">
                <ShelfDisclosure v-for="(text, language) in profile.creatorNotesMultilingual" :key="language" :title="`${String(language).toUpperCase()} 创作者说明`" compact><p class="whitespace-pre-wrap">{{ text }}</p></ShelfDisclosure>
              </div>
            </ContentSection>

            <ContentSection v-if="profile.systemPrompt || profile.postHistoryInstructions" title="提示词">
              <div class="grid grid-cols-2 gap-2.5 max-[760px]:grid-cols-1">
                <div v-if="profile.systemPrompt" class="rounded-lg border border-shelf-line bg-white/[.018] p-4"><h4 class="mb-2.5 text-[11px] font-semibold text-shelf-text-soft">System Prompt</h4><p class="whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-muted">{{ profile.systemPrompt }}</p></div>
                <div v-if="profile.postHistoryInstructions" class="rounded-lg border border-shelf-line bg-white/[.018] p-4"><h4 class="mb-2.5 text-[11px] font-semibold text-shelf-text-soft">Post-history Instructions</h4><p class="whitespace-pre-wrap text-[12px] leading-[1.8] text-shelf-muted">{{ profile.postHistoryInstructions }}</p></div>
              </div>
            </ContentSection>

            <div class="mt-3 border-t border-shelf-line pt-3">
              <ShelfDisclosure title="技术信息" meta="路径、哈希与原始文件" compact>
                <div class="grid grid-cols-2 gap-x-6 gap-y-4 max-[760px]:grid-cols-1">
                  <div><small class="mb-1 flex items-center gap-1.5 text-[9px] uppercase tracking-[.1em] text-shelf-quiet"><FileCode2 :size="13" aria-hidden="true" />Card spec</small><span class="font-mono text-[10px]">{{ character.spec || "legacy" }} {{ character.specVersion || "" }}</span></div>
                  <div><small class="mb-1 flex items-center gap-1.5 text-[9px] uppercase tracking-[.1em] text-shelf-quiet"><CalendarClock :size="13" aria-hidden="true" />Imported</small><span class="font-mono text-[10px]">{{ formatImported(character.importedAt) }}</span></div>
                  <div><small class="mb-1 text-[9px] uppercase tracking-[.1em] text-shelf-quiet">Source file</small><span class="block truncate font-mono text-[10px]" :title="character.sourceFilename">{{ character.sourceFilename }}</span></div>
                  <div><small class="mb-1 text-[9px] uppercase tracking-[.1em] text-shelf-quiet">Source size</small><span class="font-mono text-[10px]">{{ formatSize(character.sourceSize) }}</span></div>
                  <div><small class="mb-1 flex items-center gap-1.5 text-[9px] uppercase tracking-[.1em] text-shelf-quiet"><Fingerprint :size="13" aria-hidden="true" />SHA-256</small><span class="block truncate font-mono text-[10px]" :title="character.sourceHash">{{ character.sourceHash }}</span></div>
                  <div v-if="manifest.creationDate"><small class="mb-1 text-[9px] uppercase tracking-[.1em] text-shelf-quiet">Card created</small><span class="font-mono text-[10px]">{{ formatCardDate(manifest.creationDate) }}</span></div>
                  <div v-if="manifest.modifiedDate"><small class="mb-1 text-[9px] uppercase tracking-[.1em] text-shelf-quiet">Card modified</small><span class="font-mono text-[10px]">{{ formatCardDate(manifest.modifiedDate) }}</span></div>
                  <div v-if="manifest.sources.length"><small class="mb-1 text-[9px] uppercase tracking-[.1em] text-shelf-quiet">Card sources</small><span class="font-mono text-[10px]">{{ manifest.sources.join(" · ") }}</span></div>
                </div>
                <div class="mt-5 flex flex-wrap items-center gap-2 border-t border-shelf-line pt-4">
                  <a :href="`${character.sourceUrl}?download=1`" class="inline-flex h-9 items-center gap-2 rounded-lg border border-shelf-line bg-white/[.025] px-3 text-[11px] font-medium text-shelf-text-soft no-underline transition hover:border-shelf-line-strong hover:bg-white/[.05] hover:text-shelf-text"><Download :size="15" aria-hidden="true" />下载当前原件</a>
                  <ShelfButton :icon="QrCode" @click="emit('transfer', character)">二维码传输</ShelfButton>
                  <ShelfButton :icon="Trash2" variant="danger" :disabled="deleting" class="ml-auto" @click="emit('remove', character)">{{ deleting ? "正在移除…" : "移除此原件" }}</ShelfButton>
                </div>
              </ShelfDisclosure>
            </div>

            <p class="mt-5 flex items-center gap-1.5 text-[10px] leading-5 text-shelf-quiet"><Check :size="13" aria-hidden="true" />只做排版层面的确定性整理；卡片内容与脚本不会在 Shelf 中执行。</p>
          </article>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
