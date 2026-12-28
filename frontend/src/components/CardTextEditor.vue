<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Compartment, EditorState } from "@codemirror/state";
import { EditorView, highlightActiveLineGutter, keymap, lineNumbers, placeholder, type ViewUpdate } from "@codemirror/view";
import { history, historyKeymap, standardKeymap } from "@codemirror/commands";
import { getChunks, unifiedMergeView } from "@codemirror/merge";
import { ArrowDown, ListOrdered } from "@lucide/vue";
import ShelfButton from "@/components/ui/ShelfButton.vue";
import { cardPlaceholders, insertPlaceholder, placeholderExtensions } from "@/lib/cardPlaceholders";

const props = defineProps<{ modelValue: string; original: string; compare: boolean; disabled: boolean; writing?: boolean; hint?: string }>();
const emit = defineEmits<{ "update:modelValue": [text: string] }>();
const host = ref<HTMLElement>();
const changeCount = ref(0);
const comparison = new Compartment();
const editing = new Compartment();
const gutter = new Compartment();
const lineNumberKey = "studio.showLineNumbers";
const showLineNumbers = ref(true);
let view: EditorView | undefined;
let raw = props.modelValue;

if (props.writing) {
  try {
    showLineNumbers.value = localStorage.getItem(lineNumberKey) !== "false";
  } catch { /* Storage can be disabled in a private browser. */ }
}

function gutterExtension() {
  return showLineNumbers.value ? [lineNumbers(), highlightActiveLineGutter()] : [];
}

function toggleLineNumbers() {
  showLineNumbers.value = !showLineNumbers.value;
  view?.dispatch({ effects: gutter.reconfigure(gutterExtension()) });
  try {
    localStorage.setItem(lineNumberKey, String(showLineNumbers.value));
  } catch { /* Keep the current editor usable without storage. */ }
}

function compareExtension() {
  return props.compare ? unifiedMergeView({
    original: props.original.replace(/\r\n?/g, "\n"),
    mergeControls: false,
    syntaxHighlightDeletions: false,
  }) : [];
}

function editExtension() {
  return [EditorState.readOnly.of(props.disabled), EditorView.editable.of(!props.disabled)];
}

// Editor positions count a line break as one character. Apply changes to the
// raw field so untouched lines retain even mixed CRLF, CR and LF endings.
function updatedText(update: ViewUpdate): string {
  if (!raw.includes("\r")) return update.state.doc.toString();
  const starts = [0];
  const breaks: string[] = [];
  for (const match of raw.matchAll(/\r\n|\r|\n/g)) {
    starts.push(match.index + match[0].length);
    breaks.push(match[0]);
  }
  const before = update.startState.doc;
  function offset(pos: number) {
    const line = before.lineAt(pos);
    return starts[line.number - 1] + pos - line.from;
  }
  const parts: string[] = [];
  let end = 0;
  update.changes.iterChanges((from, to, _fromB, _toB, inserted) => {
    const separator = breaks[before.lineAt(from).number - 1] ?? breaks[breaks.length - 1];
    parts.push(raw.slice(end, offset(from)), inserted.sliceString(0, inserted.length, separator));
    end = offset(to);
  });
  return parts.join("") + raw.slice(end);
}

function createState() {
  return EditorState.create({ doc: raw, extensions: [
    EditorView.cspNonce.of(document.querySelector<HTMLMetaElement>('meta[name="shelf-editor-style"]')?.nonce || ""),
    gutter.of(gutterExtension()), EditorView.lineWrapping, history(),
    props.hint ? placeholder(props.hint) : [],
    props.writing ? placeholderExtensions : [],
    keymap.of([...historyKeymap, ...standardKeymap]),
    EditorView.contentAttributes.of({ id: "edit-body", "aria-labelledby": "edit-field-label", "aria-multiline": "true", spellcheck: "false" }),
    EditorView.theme({}, { dark: true }),
    editing.of(editExtension()), comparison.of(compareExtension()),
    EditorView.updateListener.of(update => {
      if (update.docChanged) {
        raw = updatedText(update);
        emit("update:modelValue", raw);
      }
      if (update.docChanged || update.transactions.some(tr => tr.reconfigured)) {
        changeCount.value = getChunks(update.state)?.chunks.length || 0;
      }
    }),
  ] });
}
onMounted(() => {
  view = new EditorView({ state: createState(), parent: host.value });
  changeCount.value = getChunks(view.state)?.chunks.length || 0;
});
watch(() => props.modelValue, value => {
  if (!view || value === raw) return;
  raw = value;
  view.setState(createState());
  changeCount.value = getChunks(view.state)?.chunks.length || 0;
});
watch(() => props.compare, () => view?.dispatch({ effects: comparison.reconfigure(compareExtension()) }));
watch(() => props.disabled, () => view?.dispatch({ effects: editing.reconfigure(editExtension()) }));
onBeforeUnmount(() => view?.destroy());

function focusRange(start = -1, length = 0) {
  if (!view) return;
  view.focus();
  if (start < 0) return;
  const anchor = raw.slice(0, start).replace(/\r\n/g, "\n").length;
  const head = anchor + raw.slice(start, start + length).replace(/\r\n/g, "\n").length;
  view.dispatch({ selection: { anchor, head }, effects: EditorView.scrollIntoView(anchor, { y: "center" }) });
}
function nextChange() {
  if (!view) return;
  const chunks = getChunks(view.state)?.chunks;
  if (!chunks?.length) return;
  const cursor = view.state.selection.main.head;
  const next = chunks.find(chunk => chunk.fromB > cursor) || chunks[0];
  view.dispatch({ selection: { anchor: next.fromB }, effects: EditorView.scrollIntoView(next.fromB, { y: "center" }) });
  view.focus();
}
function splitAtCursor() {
  const range = view?.state.selection.main;
  if (!range) return;
  function offset(pos: number) {
    let end = pos;
    for (let i = raw.indexOf("\r\n"); i >= 0 && i < end; i = raw.indexOf("\r\n", i + 2)) end++;
    return end;
  }
  const start = offset(range.from);
  const end = range.empty ? raw.length : offset(range.to);
  if (start === end || end - start === raw.length) return;
  return { rest: raw.slice(0, start) + raw.slice(end), extracted: raw.slice(start, end) };
}
defineExpose({ focusRange, splitAtCursor });
</script>

<template>
  <div class="flex min-h-36 min-w-0 flex-1 flex-col overflow-hidden rounded-lg border border-shelf-line bg-shelf-surface focus-within:border-shelf-line-strong">
    <div v-if="compare" class="flex flex-wrap items-center gap-x-3 border-b border-shelf-line px-3 py-1 text-xs text-shelf-muted">
      <span role="status">{{ changeCount ? `${changeCount} 处改动` : "与原文一致" }}</span>
      <template v-if="changeCount">
        <span class="text-red-300">− 原文</span><span class="text-emerald-300">+ 修订</span>
        <ShelfButton class="ml-auto" variant="quiet" :icon="ArrowDown" @click="nextChange">下一处改动</ShelfButton>
      </template>
    </div>
    <div v-if="writing" role="group" aria-label="正文工具" class="flex shrink-0 items-center gap-1.5 border-b border-shelf-line pb-2">
      <ShelfButton v-for="item in cardPlaceholders" :key="item.text" :disabled="disabled"
        class="shrink-0 !h-8 !gap-2 !rounded-md !px-2" :title="'插入' + item.label + '占位符 (Alt+' + item.key + ')'"
        :aria-keyshortcuts="'Alt+' + item.key" @mousedown.prevent @click="insertPlaceholder(view, item.text)">
        <span class="font-mono text-xs">{{ item.text }}</span>
        <kbd aria-hidden="true" class="hidden font-sans text-[10px] text-shelf-muted sm:inline">Alt+{{ item.key }}</kbd>
      </ShelfButton>
      <slot name="after-placeholders" />
      <ShelfButton variant="quiet" :icon="ListOrdered" aria-label="行号" class="ml-auto shrink-0 !h-8 !gap-1.5 !px-2"
        :class="showLineNumbers && '!bg-shelf-soft !text-shelf-text-soft'"
        :aria-pressed="showLineNumbers" :title="showLineNumbers ? '隐藏行号' : '显示行号'"
        @mousedown.prevent @click="toggleLineNumbers"><span class="max-[390px]:hidden">行号</span></ShelfButton>
    </div>
    <div ref="host" class="card-editor-text min-h-0 flex-1" :class="{ writing }" />
  </div>
</template>

<style scoped>
.card-editor-text :deep(.cm-editor) { height: 100%; font-size: 14px; }
.card-editor-text :deep(.cm-focused) { outline: none; }
.card-editor-text :deep(.cm-scroller) { font-family: var(--font-sans); line-height: 1.85; overflow: auto; }
.card-editor-text :deep(.cm-content) { padding: 12px 0; caret-color: var(--color-shelf-text); }
.card-editor-text :deep(.cm-line) { padding-inline: 10px; }
.writing :deep(.cm-scroller) { font-size: 16px; line-height: 2; }
.writing :deep(.cm-line) { padding-inline: 0 8px; }
.writing :deep(.cm-placeholder) { color: var(--color-shelf-quiet); }
.writing :deep(.cm-content) { padding-bottom: 20vh; }
.card-editor-text :deep(.cm-gutters) { background: var(--color-shelf-surface); color: var(--color-shelf-quiet); border-color: var(--color-shelf-line); font-family: var(--font-mono); }
.card-editor-text :deep(.cm-activeLineGutter) { color: var(--color-shelf-text); background: var(--color-shelf-soft); }
.writing :deep(.cm-gutters) { background: var(--color-shelf-canvas); border: none; }
.writing :deep(.cm-lineNumbers .cm-gutterElement) { padding: 0 14px 0 2px; font-size: 12px; line-height: 32px; }
.writing :deep(.cm-activeLineGutter) { background: transparent; color: var(--color-shelf-text-soft); }
.writing :deep(.cm-card-placeholder) { color: #e6c58b; }
.card-editor-text :deep(.cm-deletedChunk) { background-color: #40272b; }
.card-editor-text :deep(.cm-deletedText) { text-decoration: line-through; }
.card-editor-text :deep(.cm-merge-b .cm-changedLine) { background-color: #21362c; }
</style>
