<script setup lang="ts">
import { computed, ref } from "vue";
import { Feather } from "@lucide/vue";
import type { Character } from "@/types";
import { manifestOf } from "@/lib/format";
import { drafts, type Parts } from "@/lib/studio";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import StudioDialog from "./StudioDialog.vue";

const props = defineProps<{ character: Character }>();
const emit = defineEmits<{ close: []; created: [id: string] }>();
const original = ref(!props.character.personalManifest);
const manifest = computed(() => !original.value && props.character.personalManifest || manifestOf(props.character));
const busy = ref(false);
const error = ref("");
function preset(full: boolean): Parts {
  return { profile: true, fields: true, book: true, openings: true, cover: full, regex: full, extensions: full };
}
const parts = ref(preset(true));
const choices = computed(() => [
  ["profile", "作者、简介与标签"], ["cover", "封面"],
  ["fields", "角色设定与提示词"], ["book", "世界书", manifest.value.characterBook?.entryCount ?? 0],
  ["openings", "开场白", manifest.value.greetings.alternateCount + 1], ["regex", "正则与美化", manifest.value.regexScripts.length],
  ["extensions", "其他扩展、脚本与高级条目规则"],
] as const);
function matches(full: boolean) {
  const expected = preset(full);
  return choices.value.every(([key]) => expected[key] === parts.value[key]);
}
async function create() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    const d = await drafts.create(props.character.id, original.value, parts.value);
    emit("created", d.id);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "无法创建二创草稿";
  } finally { busy.value = false; }
}
</script>

<template>
  <StudioDialog :title="'基于「' + character.name + '」二创'" description="在工作台创建独立草稿，原卡与个人修订保持不变。" :busy="busy" @close="emit('close')">
    <fieldset class="space-y-5 p-5 text-sm" :disabled="busy">
      <div class="flex flex-wrap items-center gap-4 text-xs">
        <span class="text-shelf-muted">来源版本</span>
        <label v-if="character.personalManifest" class="flex items-center gap-2"><input v-model="original" type="radio" :value="false" class="accent-amber-200">个人修订</label>
        <label class="flex items-center gap-2"><input v-model="original" type="radio" :value="true" class="accent-amber-200">作者原版</label>
      </div>
      <div class="grid grid-cols-2 gap-2">
        <ShelfButton v-for="full in [true, false]" :key="String(full)" :aria-pressed="matches(full)" class="!h-10 !text-xs"
          :class="matches(full) && '!border-amber-200/40 !bg-amber-200/10 !text-amber-200'" @click="parts = preset(full)">{{ full ? "完整继承" : "仅保留文字" }}</ShelfButton>
      </div>
      <div>
        <h3 class="mb-3 text-xs text-shelf-muted">继承内容</h3>
        <div class="grid gap-2 sm:grid-cols-2">
          <label v-for="[key, label, count] in choices" :key="key" class="flex min-h-10 cursor-pointer items-center gap-2.5 rounded-lg bg-shelf-surface px-3 py-2 text-xs text-shelf-text-soft last:col-span-full hover:bg-shelf-soft">
            <input v-model="parts[key]" type="checkbox" class="size-3.5 accent-amber-200">{{ label }}
            <span v-if="count != null" class="ml-auto text-shelf-muted">{{ count }} 条</span>
          </label>
        </div>
      </div>
      <p class="text-xs leading-5 text-shelf-muted">{{ parts.extensions ? "原卡脚本可能依赖特定条目、开场或正则。更改继承范围后请检查这些引用。" : "新建 V3 卡，只保留基础触发条件。没有关键词的按需条目将关闭。正文内的 HTML、变量和标签仍会保留。" }}</p>
      <p v-if="error" role="alert" class="text-xs text-red-300">{{ error }}</p>
    </fieldset>
    <template #footer>
      <ShelfButton variant="quiet" :disabled="busy" @click="emit('close')">取消</ShelfButton>
      <ShelfButton :icon="Feather" class="!bg-amber-200 !text-shelf-canvas hover:!bg-amber-100" :disabled="busy" @click="create">{{ busy ? "正在创建…" : "创建二创草稿" }}</ShelfButton>
    </template>
  </StudioDialog>
</template>
