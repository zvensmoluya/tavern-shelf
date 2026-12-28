<script setup lang="ts">
import { ImagePlus, X } from "@lucide/vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import type { Manuscript } from "@/lib/studio";

defineProps<{ body: Manuscript; cover: string; busy: boolean; copied: boolean }>();
const emit = defineEmits<{ cover: [file?: File] }>();
function upload(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (file) emit("cover", file);
}
</script>

<template>
  <section class="mx-auto max-w-2xl">
    <h2 class="mb-7 text-2xl font-semibold">卡片资料</h2>
    <div class="grid grid-cols-[144px_minmax(0,1fr)] gap-7 max-sm:grid-cols-1">
      <div>
        <label class="group relative grid aspect-[2/3] w-36 cursor-pointer place-items-center overflow-hidden rounded-xl border border-dashed border-shelf-line-strong bg-shelf-surface text-shelf-muted hover:border-amber-200/50 focus-within:ring-1 focus-within:ring-amber-200">
          <input type="file" class="sr-only" accept="image/png,image/jpeg" aria-label="选择封面" :disabled="busy" @change="upload">
          <img v-if="cover" :src="cover" alt="草稿封面" class="absolute inset-0 size-full object-cover">
          <span class="relative flex flex-col items-center gap-2 rounded-lg p-3 text-xs" :class="cover && 'bg-black/70 text-white opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'">
            <ImagePlus :size="22" />{{ cover ? "更换封面" : "添加封面" }}
          </span>
        </label>
        <ShelfButton v-if="cover" class="mt-1" :icon="X" variant="quiet" :disabled="busy" @click="emit('cover')">移除封面</ShelfButton>
        <p v-else class="mt-2 text-xs leading-5 text-shelf-muted">PNG / JPEG<br>最多 1600 万像素</p>
      </div>
      <div class="space-y-5">
        <label class="studio-label">作品名称
          <input v-model="body.name" placeholder="例如，雨夜里的便利店" class="studio-input">
        </label>
        <div class="studio-label">
          <label for="studio-character-name">角色名 <code v-pre class="text-amber-200">{{char}}</code></label>
          <input id="studio-character-name" v-model="body.characterName" placeholder="例如，林夏" class="studio-input" aria-describedby="studio-name-hint">
          <p id="studio-name-hint" class="leading-5">设定和开场共用这个名字。留空时默认使用作品名称。</p>
        </div>
        <div class="grid grid-cols-[minmax(0,2fr)_minmax(0,1fr)] gap-3">
          <label class="studio-label">作者<input v-model="body.creator" class="studio-input" placeholder="署名"></label>
          <label class="studio-label">版本<input v-model="body.version" class="studio-input" placeholder="1.0"></label>
        </div>
        <label class="studio-label">标签<input class="studio-input" placeholder="用逗号分隔" :value="body.tags.join('，')" @change="body.tags = ($event.target as HTMLInputElement).value.split(/[,，]/).map(t => t.trim()).filter(Boolean)"></label>
      </div>
    </div>
    <label class="studio-label mt-6">作者说明<textarea v-model="body.notes" rows="6" class="studio-input leading-7" placeholder="给读者的简介、玩法或注意事项…" /></label>
    <div v-if="copied" class="mt-5 break-words rounded-lg border border-shelf-line px-4 py-3 text-xs leading-6 text-shelf-muted">
      <p v-if="body.remix" class="text-shelf-text-soft">二创来源 · {{ body.remix.name || "未命名作品" }} · {{ body.remix.creator || "未知作者" }} · {{ body.remix.personal ? "个人修订" : "作者原版" }}</p>
      <p v-if="!body.remix || body.remix.parts.extensions || body.remix.parts.regex">更改条目标题和开场占位符前，请检查原卡的正则或脚本引用。</p>
      <p v-else>未继承原卡正则与扩展。正文中的标签仍按原文保留。</p>
    </div>
  </section>
</template>
