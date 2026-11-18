<template>
  <div class="min-w-0">
    <template v-for="(event, index) in items" :key="event.id">
      <h4 v-if="index === 0 || day(event.created_at) !== day(items[index - 1]!.created_at)" class="border-b border-gray-100 bg-gray-50 px-4 py-2 text-xs font-medium text-gray-500 dark:border-dark-700 dark:bg-dark-900">{{ day(event.created_at) }}</h4>
      <article class="border-b border-gray-100 px-4 py-3 dark:border-dark-700" :class="event.id > readThrough ? 'bg-primary-50/50 dark:bg-primary-900/10' : ''">
        <div class="flex items-start gap-2">
          <span class="mt-0.5 shrink-0 rounded px-1.5 py-0.5 text-[11px] font-semibold" :class="event.kind === 'added' ? 'bg-emerald-100 text-emerald-800' : event.kind === 'removed' ? 'bg-rose-100 text-rose-800' : 'bg-amber-100 text-amber-800'">{{ t(`catalogueChanges.${event.kind}`) }}</span>
          <div class="min-w-0 flex-1">
            <div class="break-words text-sm font-semibold text-gray-900 [overflow-wrap:anywhere] dark:text-white">{{ event.model || t('catalogueChanges.group') }}</div>
            <div class="mt-1 break-words text-xs text-gray-500 dark:text-dark-400">{{ event.group_name }} · {{ time(event.created_at) }}</div>
            <div v-for="(price, p) in (expanded || open.has(event.id) ? event.changes : event.changes.slice(0, 2))" :key="p" class="mt-1.5 break-words text-xs [overflow-wrap:anywhere]">
              <span class="text-gray-500">{{ t(`catalogueChanges.fields.${price.field}`) }} {{ price.spec }} </span>
              <template v-if="event.kind === 'price'"><del class="text-gray-400">{{ amount(price.before, price.unit) }}</del><span class="mx-1 text-gray-400">→</span></template>
              <strong class="text-gray-800 dark:text-gray-100">{{ amount(event.kind === 'removed' ? price.before : price.after, price.unit) }}</strong>
              <span v-if="price.before !== null && price.after !== null && price.before !== price.after" class="ml-1 font-semibold" :class="price.after > price.before ? 'text-rose-600' : 'text-emerald-600'">{{ price.after > price.before ? '↑ ' + t('catalogueChanges.up') : '↓ ' + t('catalogueChanges.down') }}</span>
            </div>
            <button v-if="!expanded && !open.has(event.id) && event.changes.length > 2" class="mt-2 text-xs text-primary-600" @click="open.add(event.id)">{{ t('catalogueChanges.details') }} ({{ event.changes.length }})</button>
          </div>
        </div>
      </article>
    </template>
  </div>
</template>
<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CatalogueChange } from '@/api/catalogueChanges'
defineProps<{ items: CatalogueChange[]; readThrough: number; expanded?: boolean }>()
const { t, locale } = useI18n()
const open = reactive(new Set<number>())
const day = (v: string) => new Date(v).toLocaleDateString(locale.value)
const time = (v: string) => new Date(v).toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit' })
function amount(value: number | null, unit: string) {
  if (value === null) return t('catalogueChanges.unset')
  const scaled = unit === 'token' ? value * 1e6 : value
  const formatted = scaled.toLocaleString(locale.value, { maximumFractionDigits: 8 })
  return unit === 'multiplier' ? `${formatted}×` : `$${formatted}/${t(`catalogueChanges.units.${unit}`)}`
}
</script>
