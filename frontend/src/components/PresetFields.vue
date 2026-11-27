<script setup lang="ts">
import ShelfDisclosure from "@/components/ui/ShelfDisclosure.vue";
import { fieldName, visibleWhitespace } from "@/lib/presets";
import type { PresetField } from "@/types";

defineProps<{ fields: PresetField[]; section?: string }>();

function displayValue(field: PresetField, section?: string) {
  if (section === "samplers" && field.format === "json") {
    const sequence: unknown = JSON.parse(field.value);
    if (Array.isArray(sequence) && sequence.length && sequence.every(item => typeof item === "string" || Number.isSafeInteger(item))) {
      return sequence.join(" → ");
    }
  }
  if (field.key === "injection_position" && field.format === "literal") {
    if (field.value === "0") return "按编排顺序";
    if (field.value === "1") return "插入聊天历史";
  }
  if (!field.format) return visibleWhitespace(field.value) || field.value;
  if (field.format === "literal" && (field.value === "true" || field.value === "false")) {
    return field.value === "true" ? "是" : "否";
  }
  return field.value;
}
</script>

<template>
  <dl class="min-w-0 divide-y divide-shelf-line">
    <div v-for="field in fields" :key="field.key" class="min-w-0 py-3 first:pt-0 last:pb-0">
      <template v-if="section === 'other' || section === 'extensions' || (section === 'messages' && fields.length > 1)">
        <dt class="sr-only">{{ field.key }}</dt>
        <dd>
          <ShelfDisclosure :title="fieldName(field.key) || field.key" compact>
            <p v-if="fieldName(field.key)" class="mb-2 font-mono text-[11px] text-shelf-quiet">{{ field.key }}</p>
            <div v-if="field.entries" class="space-y-2">
              <ShelfDisclosure v-for="(entry, index) in field.entries" :key="index" :title="entry.name || ('正则脚本 ' + (index + 1))" compact>
                <PresetFields :fields="entry.fields" />
              </ShelfDisclosure>
            </div>
            <pre v-else class="whitespace-pre-wrap wrap-anywhere font-mono text-xs leading-6 text-shelf-text-soft">{{ displayValue(field, section) }}</pre>
          </ShelfDisclosure>
        </dd>
      </template>
      <template v-else>
        <dt class="mb-1 flex flex-wrap items-baseline gap-x-2 wrap-anywhere text-xs font-medium text-shelf-muted">
          {{ fieldName(field.key) || field.key }}
          <small v-if="fieldName(field.key)" class="font-mono text-[10px] text-shelf-quiet">{{ field.key }}</small>
        </dt>
        <dd class="whitespace-pre-wrap wrap-anywhere text-[13px] leading-6 text-shelf-text-soft" :class="{'font-mono': section !== 'templates' || field.key !== 'content'}">{{ displayValue(field, section) }}</dd>
      </template>
    </div>
  </dl>
</template>
