<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { AlertCircle, BookOpenText, LoaderCircle, SearchX, SlidersHorizontal } from "@lucide/vue";
import CharacterOrganizerBar from "@/components/CharacterOrganizerBar.vue";
import CharacterDetailDialog from "@/components/CharacterDetailDialog.vue";
import DropImportOverlay from "@/components/DropImportOverlay.vue";
import EmptyLibrary from "@/components/EmptyLibrary.vue";
import LibraryCard from "@/components/LibraryCard.vue";
import LibraryHeader from "@/components/LibraryHeader.vue";
import LinkImportDialog from "@/components/LinkImportDialog.vue";
import ResourceCard from "@/components/ResourceCard.vue";
import ResourceDetailDialog from "@/components/ResourceDetailDialog.vue";
import ShelfRail from "@/components/ShelfRail.vue";
import ShelfToolsPanel from "@/components/ShelfToolsPanel.vue";
import TransferDialog from "@/components/TransferDialog.vue";
import { adjacentCharacters, membersOf, groupID, contentID } from "@/lib/associations";
import { presetTypes } from "@/lib/presets";
import { api } from "@/lib/api";
import type { Character, CharacterOrganization, Collection, ConnectorPairing, ConnectorStatus, LibrarySection, ShelfResource, ShelfStatus, TransferTarget, TrashItem } from "@/types";

const CharacterEditor = defineAsyncComponent(() => import("@/components/CharacterEditor.vue"));
const Studio = defineAsyncComponent(() => import("@/components/studio/Studio.vue"));
const studio = ref<{ leave: () => Promise<boolean> }>();
const RemixDialog = defineAsyncComponent(() => import("@/components/studio/RemixDialog.vue"));
const initialDraft = ref("");
const remixing = ref(false);
const characters = ref<Character[]>([]);
const resources = ref<ShelfResource[]>([]);
const collections = ref<Collection[]>([]);
const status = ref<ShelfStatus | null>(null);
const connectorStatus = ref<ConnectorStatus | null>(null);
const connectorPairing = ref<ConnectorPairing | null>(null);
const trashItems = ref<TrashItem[]>([]);
const activeSection = ref<LibrarySection>("characters");
const query = ref("");
const loading = ref(true);
const refreshing = ref(false);
const toolsOpen = ref(false);
const selectedID = ref<string | null>(null);
const selectedResourceID = ref<string | null>(null);
const transferTarget = ref<TransferTarget | null>(null);
const deleting = ref(false);
const toolBusy = ref(false);
const importing = ref(false);
const linkImportOpen = ref(false);
const savingOrganization = ref(false);
const activeCharacterView = ref("all");
const characterSort = ref("newest");
const characterFormat = ref("all");
const characterFeature = ref("all");
const characterTag = ref("");
const importAttention = ref<{ id: string; message: string } | null>(null);
const revisionBusy = ref(false);
const notice = ref<{ message: string; error: boolean } | null>(null);
let noticeTimer: ReturnType<typeof setTimeout> | null = null;
let pollTimer: ReturnType<typeof setInterval> | null = null;

const shelf = characters;
const expandRelated = ref(false);
const lastViewed = new Map<string, string>();
watch(selectedID, id => {
  const character = characters.value.find(item => item.id === id);
  if (character) lastViewed.set(groupID(character), character.id);
});
const shelfCards = computed(() => {
  const groups = new Map<string, Character[]>();
  for (const character of filteredCharacters.value) {
    const key = groupID(character);
    groups.set(key, [...(groups.get(key) || []), character]);
  }
  return [...groups.values()].flatMap(matching => {
    const total = membersOf(characters.value, matching[0]!).length;
    return (expandRelated.value ? matching : matching.slice(0, 1)).map(character => ({ character, total, matching }));
  });
});
function openShelfCard(character: Character) {
  const remembered = lastViewed.get(groupID(character));
  selectedID.value = !expandRelated.value && filteredCharacters.value.some(item => item.id === remembered && groupID(item) === groupID(character)) ? remembered! : character.id;
}

const filteredCharacters = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase();
  const recentThreshold = Date.now() - 30 * 24 * 60 * 60 * 1000;
  const filtered = shelf.value.filter(character => {
    if (activeCharacterView.value === "favorites" && !character.favorite) return false;
    if (activeCharacterView.value === "recent" && new Date(character.importedAt).getTime() < recentThreshold) return false;
    if (activeCharacterView.value === "unfiled" && character.collectionIds.length) return false;
    if (!["all", "favorites", "recent", "unfiled"].includes(activeCharacterView.value) && !character.collectionIds.includes(activeCharacterView.value)) return false;
    if (characterFormat.value !== "all" && character.sourceFormat.toLocaleLowerCase() !== characterFormat.value) return false;
    if (characterFeature.value === "worldbook" && !character.hasWorldbook) return false;
    if (characterFeature.value === "regex" && !character.hasRegex) return false;
    if (characterFeature.value === "extensions" && !character.hasExtensions) return false;
    if (characterFeature.value === "interactive" && !character.hasInteractive) return false;
    if (characterTag.value && !character.tags.some(tag => tag.toLocaleLowerCase() === characterTag.value.toLocaleLowerCase())) return false;
    return !needle || `${character.name} ${character.creator || ""} ${(character.tags || []).join(" ")} ${character.note || ""}`.toLocaleLowerCase().includes(needle);
  });
  return adjacentCharacters([...filtered].sort((left, right) => {
    if (characterSort.value === "oldest") return new Date(left.importedAt).getTime() - new Date(right.importedAt).getTime();
    if (characterSort.value === "name") return left.name.localeCompare(right.name, undefined, { sensitivity: "base" });
    if (characterSort.value === "creator") return (left.creator || "").localeCompare(right.creator || "", undefined, { sensitivity: "base" }) || left.name.localeCompare(right.name);
    if (characterSort.value === "favorite") return Number(right.favorite) - Number(left.favorite) || new Date(right.importedAt).getTime() - new Date(left.importedAt).getTime();
    return new Date(right.importedAt).getTime() - new Date(left.importedAt).getTime();
  }));
});

const availableTags = computed(() => [...new Set(characters.value.flatMap(character => character.tags || []))].sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" })));
const activeCharacterViewLabel = computed(() => collections.value.find(collection => collection.id === activeCharacterView.value)?.name || ({ all: "全部角色", favorites: "收藏角色", recent: "最近加入", unfiled: "未分类角色" } as Record<string, string>)[activeCharacterView.value] || "角色");

const sectionResources = computed(() => resources.value.filter(resource =>
  activeSection.value === "worldbooks" ? resource.kind === "worldbook" : resource.kind === "preset",
));

const filteredResources = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase();
  if (!needle) return sectionResources.value;
  return sectionResources.value.filter(resource =>
    `${resource.name} ${resource.description || ""} ${resource.subtype || ""} ${presetTypes[resource.subtype || ""] || ""} ${resource.sourceFilename}`.toLocaleLowerCase().includes(needle),
  );
});

const sectionMeta = computed(() => {
  if (activeSection.value === "worldbooks") {
    return { title: "世界书", count: sectionResources.value.length, countLabel: "本世界书", placeholder: "搜索世界书名称或文件名" };
  }
  if (activeSection.value === "presets") {
    return { title: "预设", count: sectionResources.value.length, countLabel: "个预设", placeholder: "搜索预设名称或类型" };
  }
  return { title: "角色", count: shelf.value.length, countLabel: "位角色", placeholder: "搜索角色、创作者或标签" };
});

const editingID = ref<string | null>(null);
const selected = computed(() => characters.value.find(character => character.id === selectedID.value) || null);
const selectedResource = computed(() => resources.value.find(resource => resource.id === selectedResourceID.value) || null);

function showNotice(message: string, error = false, timeout = 4500) {
  if (noticeTimer) clearTimeout(noticeTimer);
  notice.value = { message, error };
  if (timeout) noticeTimer = setTimeout(() => { notice.value = null; }, timeout);
}

async function loadLibrary(quiet = false) {
  if (!quiet) refreshing.value = true;
  try {
    const [nextCharacters, nextResources, nextCollections] = await Promise.all([api.listCharacters(), api.listResources(), api.listCollections()]);
    if (!loading.value) {
      const added = nextCharacters.filter(item => !characters.value.some(existing => existing.id === item.id));
      const newest = added[0];
      if (newest) {
        const previous = characters.value.filter(item => groupID(item) === groupID(newest));
        if (previous.length) {
          const sameContent = previous.some(item => contentID(item) === contentID(newest));
          const newCover = newest.avatarUrl && (!newest.coverHash || !previous.some(item => item.coverHash === newest.coverHash));
          importAttention.value = { id: newest.id, message: sameContent ? `「${newest.name}」已独立收藏，${newCover ? '封面不同，' : ''}数据与已收藏的卡一致` : `「${newest.name}」已独立收藏，并关联到相同名称与作者的卡` };
        } else if (characters.value.some(item => item.name === newest.name)) {
          importAttention.value = { id: newest.id, message: `「${newest.name}」可能与已有卡相关，已独立保存，可查看并关联` };
        }
      }
    }
    characters.value = nextCharacters;
    resources.value = nextResources;
    collections.value = nextCollections;
    if (!["all", "favorites", "recent", "unfiled"].includes(activeCharacterView.value) && !nextCollections.some(collection => collection.id === activeCharacterView.value)) activeCharacterView.value = "all";
    if (selectedID.value && !selected.value) {
      selectedID.value = null;
      editingID.value = null;
    }
    if (selectedResourceID.value && !selectedResource.value) selectedResourceID.value = null;
  } catch (error) {
    showNotice(`无法读取 Library：${error instanceof Error ? error.message : "未知错误"}`, true, 0);
  } finally {
    loading.value = false;
    refreshing.value = false;
  }
}

async function loadStatus() {
  try {
    status.value = await api.status();
  } catch {
    // Polling will retry without interrupting Library browsing.
  }
}

async function loadConnectorStatus() {
  try {
    connectorStatus.value = await api.connectorStatus();
    if (connectorPairing.value && new Date(connectorPairing.value.expiresAt).getTime() <= Date.now()) connectorPairing.value = null;
  } catch {
    // Polling will retry.
  }
}

async function beginConnectorPairing() {
  toolBusy.value = true;
  try {
    connectorPairing.value = await api.beginConnectorPairing();
    await loadConnectorStatus();
  } catch (error) {
    showNotice(`无法生成配对码：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function revokeConnectorPairing() {
  toolBusy.value = true;
  try {
    await api.revokeConnectorPairing();
    connectorPairing.value = null;
    await loadConnectorStatus();
    showNotice("已撤销 SillyTavern 配对");
  } catch (error) {
    showNotice(`无法撤销配对：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function loadTrash() {
	try {
		trashItems.value = await api.listTrash();
	} catch {
		// The next tools refresh will retry without interrupting Library browsing.
	}
}

function toggleTools() {
	toolsOpen.value = !toolsOpen.value;
	if (toolsOpen.value) void loadTrash();
}

function downloadBackup() {
	const link = document.createElement("a");
	link.href = "/api/backup";
	link.download = "";
	document.body.appendChild(link);
	link.click();
	link.remove();
	showNotice("正在生成完整 Library 备份，浏览器会在准备好后开始下载");
}

async function restoreBackup(file: File) {
	toolBusy.value = true;
	try {
		const result = await api.restoreBackup(file);
		await Promise.all([loadLibrary(true), loadStatus(), loadTrash()]);
		const parts = [`恢复 ${result.imported} 项`];
		if (result.duplicates) parts.push(`${result.duplicates} 项已存在`);
		if (result.failed) parts.push(`${result.failed} 项失败`);
		showNotice(result.failed && result.issues?.length ? `${parts.join(" · ")}；${result.issues[0].file}：${result.issues[0].error}` : parts.join(" · "), result.failed > 0, result.failed ? 8000 : 4500);
	} catch (error) {
		showNotice(`无法恢复备份：${error instanceof Error ? error.message : "未知错误"}`, true, 8000);
	} finally {
		toolBusy.value = false;
	}
}

async function restoreTrash(item: TrashItem) {
	toolBusy.value = true;
	try {
		const result = await api.restoreTrash(item.id);
		await Promise.all([loadLibrary(true), loadTrash()]);
		showNotice(result.duplicates ? `“${item.name}”已在 Library，Trash 副本已清理` : `已恢复“${item.name}”`);
	} catch (error) {
		showNotice(`恢复失败：${error instanceof Error ? error.message : "Trash 原文件仍被保留"}`, true);
	} finally {
		toolBusy.value = false;
	}
}

async function openInbox(path?: string) {
  if (!status.value) return;
  const directory = path || status.value.paths.inboxes[0] || status.value.paths.inbox;
  toolBusy.value = true;
  try {
    if (status.value.desktop.available) {
      await api.openInbox(directory);
    } else {
      await navigator.clipboard.writeText(directory);
      showNotice("Inbox 路径已复制");
    }
  } catch (error) {
    showNotice(`无法打开 Inbox：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function selectSection(section: LibrarySection, draftID = "") {
  if (studio.value && !(await studio.value.leave())) return;
  initialDraft.value = draftID;
  remixing.value = false;
  activeSection.value = section;
  query.value = "";
  toolsOpen.value = false;
  selectedID.value = null;
  selectedResourceID.value = null;
}

async function showSavedWorldbook(characterID: string, resourceID: string, duplicate: boolean) {
  await loadLibrary(true);
  if (selectedID.value === characterID && !editingID.value && resources.value.some(item => item.id === resourceID)) {
    selectSection("worldbooks");
    selectedResourceID.value = resourceID;
  }
  showNotice(duplicate ? "这份世界书已在库中" : "已另存为独立世界书");
}

function replaceCharacter(updated: Character) {
  const index = characters.value.findIndex(character => character.id === updated.id);
  if (index >= 0) characters.value[index] = updated;
}

async function organizeCharacter(character: Character, organization: CharacterOrganization, message = "收藏信息已保存") {
  savingOrganization.value = true;
  try {
    replaceCharacter(await api.organizeCharacter(character.id, organization));
    collections.value = await api.listCollections();
    showNotice(message);
  } catch (error) {
    showNotice(`无法保存收藏信息：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    savingOrganization.value = false;
  }
}

function toggleFavorite(character: Character) {
  void organizeCharacter(character, { favorite: !character.favorite, note: character.note || "", collectionIds: character.collectionIds }, character.favorite ? "已取消收藏" : "已加入收藏");
}

async function splitImported() {
  if (!importAttention.value || revisionBusy.value) return;
  revisionBusy.value = true;
  try { await api.changeAssociation(importAttention.value.id, "split"); await loadLibrary(true); importAttention.value = null; showNotice("已移出关联"); }
  catch (error) { showNotice(`拆分失败：${error instanceof Error ? error.message : '未知错误'}`, true); }
  finally { revisionBusy.value = false; }
}

function saveSelectedOrganization(organization: CharacterOrganization) {
  if (selected.value) void organizeCharacter(selected.value, organization);
}

async function createCollection() {
  const name = window.prompt("新收藏夹名称")?.trim();
  if (!name) return;
  try {
    const collection = await api.createCollection(name);
    collections.value = await api.listCollections();
    activeCharacterView.value = collection.id;
    showNotice(`已创建收藏夹“${collection.name}”`);
  } catch (error) {
    showNotice(`无法创建收藏夹：${error instanceof Error ? error.message : "未知错误"}`, true);
  }
}

async function renameActiveCollection() {
  const collection = collections.value.find(value => value.id === activeCharacterView.value);
  if (!collection) return;
  const name = window.prompt("重命名收藏夹", collection.name)?.trim();
  if (!name || name === collection.name) return;
  try {
    await api.renameCollection(collection.id, name);
    collections.value = await api.listCollections();
    showNotice(`收藏夹已重命名为“${name}”`);
  } catch (error) {
    showNotice(`无法重命名收藏夹：${error instanceof Error ? error.message : "未知错误"}`, true);
  }
}

async function removeActiveCollection() {
  const collection = collections.value.find(value => value.id === activeCharacterView.value);
  if (!collection || !window.confirm(`删除收藏夹“${collection.name}”？\n\n其中的角色不会被删除。`)) return;
  try {
    await api.removeCollection(collection.id);
    activeCharacterView.value = "all";
    await loadLibrary(true);
    showNotice(`已删除收藏夹“${collection.name}”，角色仍保留在 Library`);
  } catch (error) {
    showNotice(`无法删除收藏夹：${error instanceof Error ? error.message : "未知错误"}`, true);
  }
}

async function addInbox() {
  if (!status.value) return;
  toolBusy.value = true;
  try {
    let path = "";
    if (status.value.desktop.available) {
      path = (await api.chooseInbox()).path;
    } else {
      path = window.prompt("输入要自动扫描的目录绝对路径")?.trim() || "";
    }
    if (!path) return;
    await api.addInbox(path);
    await loadStatus();
    showNotice("已添加长期监视目录；源文件会保留在原处");
  } catch (error) {
    showNotice(`无法添加目录：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function scanOnce() {
  if (!status.value || status.value.oneShotScan.running) return;
  toolBusy.value = true;
  try {
    let path = "";
    if (status.value.desktop.available) {
      path = (await api.chooseInbox()).path;
    } else {
      path = window.prompt("输入要扫描一次的目录绝对路径")?.trim() || "";
    }
    if (!path) return;
    await api.startScanOnce(path);
    await loadStatus();
    showNotice("已开始扫描；目录不会被记住，原文件会保留");
  } catch (error) {
    showNotice(`无法扫描目录：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function importDroppedFiles(files: File[]) {
  if (importing.value) return;
  const supported = files.filter(file => /\.(png|json)$/i.test(file.name));
  const unsupported = files.length - supported.length;
  if (!supported.length) {
    showNotice("请拖入角色卡 PNG，或角色卡、世界书、预设 JSON", true);
    return;
  }
  importing.value = true;
  let imported = 0;
  let duplicates = 0;
  const failures: string[] = [];
  try {
    for (const file of supported) {
      try {
        const result = await api.importFile(file);
        if (result.duplicate) duplicates++;
        else imported++;
      } catch (error) {
        failures.push(`${file.name}：${error instanceof Error ? error.message : "无法识别"}`);
      }
    }
    await Promise.all([loadLibrary(true), loadStatus()]);
    const summary = [`收藏 ${imported} 项`];
    if (duplicates) summary.push(`${duplicates} 项已在 Shelf`);
    if (unsupported) summary.push(`跳过 ${unsupported} 个不支持的文件`);
    if (failures.length) summary.push(`${failures.length} 项未收录`);
    showNotice(failures.length ? `${summary.join(" · ")}；${failures[0]}` : summary.join(" · "), failures.length > 0, failures.length ? 8000 : 4500);
  } finally {
    importing.value = false;
  }
}

async function removeInbox(path: string) {
  if (!status.value || status.value.paths.inboxes.length <= 1) return;
  if (!window.confirm(`停止扫描这个目录？\n\n${path}\n\n目录和其中尚未收录的文件不会被删除。`)) return;
  toolBusy.value = true;
  try {
    await api.removeInbox(path);
    await loadStatus();
    showNotice("已停止扫描该目录");
  } catch (error) {
    showNotice(`无法移除目录：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function setAutoStart(enabled: boolean) {
  if (!status.value) return;
  const previous = status.value.desktop.autoStart;
  status.value.desktop.autoStart = enabled;
  toolBusy.value = true;
  try {
    await api.setAutoStart(enabled);
  } catch (error) {
    status.value.desktop.autoStart = previous;
    showNotice(`无法更新开机自启：${error instanceof Error ? error.message : "未知错误"}`, true);
  } finally {
    toolBusy.value = false;
  }
}

async function removeCharacter(character: Character) {
  const confirmed = window.confirm(`确认移除“${character.name}”的这份原件？\n\n当前原件会移入 Shelf Trash，其他修订和封面会保留。`);
  if (!confirmed) return;
  deleting.value = true;
  try {
    await api.removeCharacter(character.id);
    selectedID.value = null;
    await loadLibrary(true);
		await loadTrash();
    showNotice(`“${character.name}”已移至 Shelf Trash`);
  } catch (error) {
    showNotice(`删除失败：${error instanceof Error ? error.message : "原始卡仍被保留"}`, true);
  } finally {
    deleting.value = false;
  }
}

async function removeResource(resource: ShelfResource) {
  const label = resource.kind === "worldbook" ? "世界书" : "预设";
  const confirmed = window.confirm(`确认从 ${label} Library 移除“${resource.name}”？\n\n原始文件会移入 Tavern Shelf 自己的 Trash，不会触碰其他文件。`);
  if (!confirmed) return;
  deleting.value = true;
  try {
    await api.removeResource(resource.id);
    selectedResourceID.value = null;
    await loadLibrary(true);
		await loadTrash();
    showNotice(`“${resource.name}”已移至 Shelf Trash`);
  } catch (error) {
    showNotice(`删除失败：${error instanceof Error ? error.message : "原始文件仍被保留"}`, true);
  } finally {
    deleting.value = false;
  }
}

function shareCharacter(character: Character) {
  transferTarget.value = { kind: "character", id: character.id, name: character.name };
}

function shareResource(resource: ShelfResource) {
  transferTarget.value = { kind: resource.kind, id: resource.id, name: resource.name };
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && toolsOpen.value) toolsOpen.value = false;
}

onMounted(() => {
  void Promise.all([loadLibrary(), loadStatus(), loadConnectorStatus(), loadTrash()]);
  pollTimer = setInterval(() => {
    void loadLibrary(true);
    void loadStatus();
    void loadConnectorStatus();
		if (toolsOpen.value) void loadTrash();
  }, 3000);
  document.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  if (pollTimer) clearInterval(pollTimer);
  if (noticeTimer) clearTimeout(noticeTimer);
  document.removeEventListener("keydown", onKeydown);
});
</script>

<template>
  <div class="grid min-h-screen grid-cols-[76px_minmax(0,1fr)] bg-shelf-canvas max-[610px]:block">
    <ShelfRail :tools-open="toolsOpen" :active-section="activeSection" @select-section="selectSection" @toggle-tools="toggleTools" />

    <Studio v-if="activeSection === 'studio'" ref="studio" :initial-draft="initialDraft" :characters="characters" :resources="resources"
      @notify="showNotice" @collected="loadLibrary(true)" @preview="transferTarget = $event" />
    <main v-else class="min-w-0 max-[610px]:pb-16">
      <LibraryHeader
        v-model:query="query"
        :count="sectionMeta.count"
        :refreshing="refreshing"
        :title="sectionMeta.title"
        :count-label="sectionMeta.countLabel"
        :search-placeholder="sectionMeta.placeholder"
        @refresh="loadLibrary()"
        @import-link="linkImportOpen = true"
      />

      <CharacterOrganizerBar
        v-if="activeSection === 'characters'"
        v-model:active-view="activeCharacterView"
        v-model:sort="characterSort"
        v-model:format="characterFormat"
        v-model:feature="characterFeature"
        v-model:tag="characterTag"
        :collections="collections"
        :tags="availableTags"
        @create-collection="createCollection"
        @rename-collection="renameActiveCollection"
        @remove-collection="removeActiveCollection"
      />

      <section class="px-9 pb-16 pt-7 max-[860px]:px-5" aria-live="polite">
        <div v-if="loading" class="grid min-h-[48vh] place-content-center justify-items-center gap-3 text-[11px] text-shelf-muted">
          <LoaderCircle :size="23" class="animate-spin" aria-hidden="true" />
          <p>正在读取 Library…</p>
        </div>

        <EmptyLibrary v-else-if="activeSection === 'characters' && !characters.length" @open-inbox="openInbox" />

        <div v-else-if="activeSection !== 'characters' && !sectionResources.length" class="grid min-h-[48vh] place-content-center justify-items-center px-4 text-center">
          <div class="mb-5 grid size-14 place-items-center rounded-2xl border border-shelf-line bg-shelf-surface text-shelf-muted">
            <BookOpenText v-if="activeSection === 'worldbooks'" :size="25" :stroke-width="1.5" aria-hidden="true" />
            <SlidersHorizontal v-else :size="25" :stroke-width="1.5" aria-hidden="true" />
          </div>
          <h2 class="text-[17px] font-semibold text-shelf-text-soft">还没有{{ activeSection === "worldbooks" ? "世界书" : "预设" }}</h2>
          <p class="mt-2 max-w-[430px] text-[11px] leading-6 text-shelf-muted">把单独分发的 SillyTavern JSON {{ activeSection === "worldbooks" ? "世界书" : "预设" }}放进任一扫描目录，Shelf 会自动识别并归入这里。</p>
        </div>

        <div v-else-if="activeSection === 'characters'">
          <header class="mb-4 flex items-center justify-between">
            <h2 class="text-[12px] font-medium text-shelf-text-soft">{{ query.trim() ? "搜索结果" : activeCharacterViewLabel }}</h2>
            <div class="flex items-center gap-3">
              <button type="button" class="text-[11px] text-shelf-muted hover:text-shelf-text" :aria-pressed="expandRelated" @click="expandRelated = !expandRelated">{{ expandRelated ? '收起关联卡' : '展开关联卡' }}</button>
              <span class="text-[10px] text-shelf-quiet">{{ filteredCharacters.length }} 张</span>
            </div>
          </header>

          <div v-if="filteredCharacters.length" class="grid grid-cols-[repeat(auto-fill,minmax(178px,1fr))] gap-x-5 gap-y-8 max-[860px]:grid-cols-[repeat(auto-fill,minmax(145px,1fr))] max-[860px]:gap-x-3.5 max-[860px]:gap-y-6">
            <LibraryCard v-for="entry in shelfCards" :key="entry.character.id" :character="entry.character" :related-count="entry.total - 1" :covers="membersOf(characters, entry.character)" :stacked="!expandRelated && entry.total > 1" :matching-count="entry.matching.length" @open="openShelfCard" @favorite="toggleFavorite" />
          </div>

          <div v-else class="grid min-h-[42vh] place-content-center justify-items-center gap-3 text-center text-shelf-muted">
            <SearchX :size="28" :stroke-width="1.4" aria-hidden="true" />
            <div><h2 class="text-[14px] font-semibold text-shelf-text-soft">没有匹配的角色</h2><p class="mt-1 text-[11px]">换一个角色名、创作者或标签试试。</p></div>
          </div>
        </div>

        <div v-else>
          <header class="mb-4 flex items-center justify-between">
            <h2 class="text-[12px] font-medium text-shelf-text-soft">{{ query.trim() ? "搜索结果" : activeSection === "worldbooks" ? "全部世界书" : "全部预设" }}</h2>
            <span class="text-[10px] text-shelf-quiet">{{ filteredResources.length }}{{ query.trim() ? ` / ${sectionResources.length}` : "" }}</span>
          </header>
          <div v-if="filteredResources.length" class="grid grid-cols-[repeat(auto-fill,minmax(250px,1fr))] gap-4 max-[680px]:grid-cols-1">
            <ResourceCard v-for="resource in filteredResources" :key="resource.id" :resource="resource" @open="selectedResourceID = $event.id" />
          </div>
          <div v-else class="grid min-h-[42vh] place-content-center justify-items-center gap-3 text-center text-shelf-muted">
            <SearchX :size="28" :stroke-width="1.4" aria-hidden="true" />
            <div><h2 class="text-[14px] font-semibold text-shelf-text-soft">没有匹配的资源</h2><p class="mt-1 text-[11px]">换一个名称、类型或文件名试试。</p></div>
          </div>
        </div>
      </section>
    </main>
  </div>

  <ShelfToolsPanel
    :open="toolsOpen"
    :status="status"
    :connector-status="connectorStatus"
    :connector-pairing="connectorPairing"
    :busy="toolBusy"
		:trash-items="trashItems"
    @close="toolsOpen = false"
    @open-inbox="openInbox"
    @add-inbox="addInbox"
    @scan-once="scanOnce"
    @remove-inbox="removeInbox"
    @set-auto-start="setAutoStart"
		@backup="downloadBackup"
		@restore-backup="restoreBackup"
                @restore-trash="restoreTrash"
    @begin-connector-pairing="beginConnectorPairing"
    @revoke-connector-pairing="revokeConnectorPairing"
  />

  <RemixDialog v-if="remixing && selected" :character="selected" @close="remixing = false" @created="selectSection('studio', $event)" />
  <CharacterDetailDialog
    @book-saved="showSavedWorldbook"
    :matching-ids="filteredCharacters.map(item => item.id)"
    :characters="characters"
    @select="selectedID = $event"
    @changed="loadLibrary(true)"
    :open="Boolean(selected) && !editingID && !remixing"
    @edit="editingID = selectedID"
    @copy-draft="remixing = true"
    :character="selected"
    :collections="collections"
    :deleting="deleting"
    :saving-organization="savingOrganization"
    @update:open="open => { if (!open) selectedID = null; }"
    @remove="removeCharacter"
    @transfer="shareCharacter"
    @organize="saveSelectedOrganization"
  />

  <CharacterEditor v-if="selected && editingID === selected.id" :key="editingID" :character="selected"
    @close="editingID = null" @saved="editingID = null; showNotice('卡片已保存'); loadLibrary(true)" />
  <DropImportOverlay v-if="activeSection !== 'studio'" :importing="importing" @import="importDroppedFiles" />
  <LinkImportDialog v-model:open="linkImportOpen" @imported="result => { showNotice(result.duplicate ? `${result.name} 已在 Shelf` : `已收藏 ${result.name}`); void loadLibrary(true); void loadStatus(); }" />

  <ResourceDetailDialog
    :open="Boolean(selectedResource)"
    :resource="selectedResource"
    :deleting="deleting"
    @update:open="open => { if (!open) selectedResourceID = null; }"
    @remove="removeResource"
    @transfer="shareResource"
  />

  <TransferDialog
    :open="Boolean(transferTarget)"
    :target="transferTarget"
    @update:open="open => { if (!open) transferTarget = null; }"
  />

  <div v-if="importAttention" role="status" class="fixed bottom-20 right-5 z-[75] w-[min(390px,calc(100vw-40px))] rounded-xl border border-shelf-line-strong bg-shelf-raised/95 p-4 text-[12px] shadow-2xl backdrop-blur">
    <p class="leading-6">{{ importAttention.message }}</p>
    <div class="mt-3 flex flex-wrap gap-3 text-[11px]">
      <button type="button" class="text-amber-200" @click="selectedID = importAttention.id; importAttention = null">查看关联卡</button>
      <button type="button" :disabled="revisionBusy" @click="splitImported">移出关联</button>
      <button type="button" class="ml-auto text-shelf-muted" @click="importAttention = null">知道了</button>
    </div>
  </div>

  <Transition enter-active-class="transition duration-150" enter-from-class="translate-y-2 opacity-0" leave-active-class="transition duration-150" leave-to-class="translate-y-2 opacity-0">
    <div v-if="notice" role="status" class="fixed bottom-5 right-5 z-[80] flex max-w-[430px] items-center gap-2 rounded-lg border px-3.5 py-2.5 text-[11px] shadow-2xl" :class="notice.error ? 'border-red-400/25 bg-[#2a1919]/95 text-red-200' : 'border-shelf-line-strong bg-shelf-raised/95 text-shelf-text-soft'">
      <AlertCircle v-if="notice.error" :size="15" aria-hidden="true" />
      {{ notice.message }}
    </div>
  </Transition>
</template>
