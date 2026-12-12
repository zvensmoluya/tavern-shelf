<script setup lang="ts">
import { computed } from "vue";
import { FilePlus2 } from "@lucide/vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import type { Decoration } from "@/lib/studio";
const props = defineProps<{ rule: Decoration }>();
const emit = defineEmits<{ addFormat: [text: string] }>();
const validTag = computed(() => /^[\p{L}_][\p{L}\p{N}_-]{0,47}$/u.test(props.rule.tag));
const sample = computed(() => "<" + props.rule.tag + ">\n" + props.rule.example + "\n</" + props.rule.tag + ">");
</script>

<template>
  <div class="space-y-5 pt-5">
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="studio-label">显示样式
        <select v-model="rule.kind" class="studio-input">
          <option value="panel">信息面板</option>
          <option value="badge">彩色标签</option>
          <option value="fold">折叠内容</option>
          <option value="custom">手写正则</option>
        </select>
      </label>
      <label v-if="rule.kind !== 'custom'" class="studio-label">标签名
        <input v-model="rule.tag" placeholder="status" class="studio-input font-mono">
        <span v-if="!validTag" role="alert" class="text-shelf-danger">填写标签名即可，无需尖括号。可用中英文、数字、下划线和连字符，字母或下划线开头。</span>
      </label>
    </div>
    <template v-if="rule.kind === 'custom'">
      <label class="studio-label">匹配表达式<input v-model="rule.pattern" class="studio-input font-mono" placeholder="/<status>([\s\S]*?)<\/status>/g"></label>
      <label class="studio-label">替换内容<textarea v-model="rule.replacement" class="studio-input font-mono" placeholder="可用 $1 引用第一个捕获组" rows="7" /></label>
      <p class="text-xs leading-6 text-shelf-muted">工作台只保存自定义规则，不运行正则、HTML 或脚本。请在 Player 中验证显示效果。</p>
    </template>
    <template v-else>
      <label class="studio-label">示例文字<textarea v-model="rule.example" class="studio-input leading-6" rows="3" /></label>
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="studio-label">模型输出示例
          <pre class="whitespace-pre-wrap break-all rounded-xl bg-shelf-surface p-4 font-mono text-sm leading-6 text-shelf-text-soft">{{ sample }}</pre>
        </div>
        <div class="studio-label">显示示意
          <div class="break-all rounded-xl border border-shelf-line p-4 text-sm leading-6 text-shelf-text-soft">
            <span v-if="!rule.enabled" class="whitespace-pre-wrap">{{ sample }}</span>
            <span v-else-if="rule.kind === 'badge'" class="rounded-full bg-[#28453e] px-3 py-1 text-[#c6f2db]">{{ rule.example }}</span>
            <details v-else-if="rule.kind === 'fold'" open><summary class="cursor-pointer">{{ rule.tag }}</summary><p class="whitespace-pre-wrap">{{ rule.example }}</p></details>
            <div v-else class="whitespace-pre-wrap border-l-[3px] border-[#86b8a3] bg-[#7daf9b]/12 px-4 py-2">{{ rule.example }}</div>
          </div>
        </div>
      </div>
      <ShelfButton :disabled="!validTag" :icon="FilePlus2" @click="emit('addFormat', '每次回复末尾，按剧情更新以下状态，保留标签和字段格式。示例\n' + sample)">把回复格式添加到设定</ShelfButton>
    </template>
    <p class="text-xs leading-6 text-shelf-muted">美化只改变回复的显示，模型仍能读到原文。状态变化规则由你在设定里编写。</p>
  </div>
</template>
