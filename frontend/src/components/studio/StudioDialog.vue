<script setup lang="ts">
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from "reka-ui";
import { X } from "@lucide/vue";
import ShelfIconButton from "@/components/ui/ShelfIconButton.vue";

defineProps<{ title: string; description: string; busy?: boolean; wide?: boolean }>();
defineEmits<{ close: [] }>();
</script>

<template>
  <DialogRoot :open="true" @update:open="open => { if (!open && !busy) $emit('close') }">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[85] bg-black/70 backdrop-blur-sm" />
      <DialogContent class="fixed left-1/2 top-1/2 z-[86] flex max-h-[94dvh] w-[calc(100%-24px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border border-shelf-line-strong bg-shelf-canvas text-shelf-text shadow-shelf-dialog"
        :class="wide ? 'h-[min(760px,94dvh)] max-w-[950px]' : 'max-w-[550px]'">
        <header class="flex shrink-0 items-start justify-between gap-3 border-b border-shelf-line px-5 py-4">
          <div class="min-w-0">
            <DialogTitle class="truncate text-lg font-semibold">{{ title }}</DialogTitle>
            <DialogDescription class="mt-1 text-xs leading-5 text-shelf-muted">{{ description }}</DialogDescription>
          </div>
          <ShelfIconButton label="关闭" :icon="X" :disabled="busy" @click="$emit('close')" />
        </header>
        <div class="shelf-scrollbar min-h-0 flex-1 overflow-auto"><slot /></div>
        <footer class="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-shelf-line px-5 py-3"><slot name="footer" /></footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
