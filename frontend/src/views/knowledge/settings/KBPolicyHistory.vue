<template>
  <div class="policy-history">
    <small v-if="entries.length === 50">{{ t('kbPolicy.recent') }}</small>
    <article v-for="entry in visible" :key="entry.id">
      <div>
        <b>{{ entry.details.actor }} → {{ entry.details.member || t('kbPolicy.default') }}</b>
        <time>{{ new Date(entry.created_at).toLocaleString() }}</time>
      </div>
      {{ describe(entry.details.before) }} → {{ describe(entry.details.after) }}
    </article>
    <p v-if="!visible.length">{{ t('kbPolicy.empty') }}</p>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { KBPolicy, PermissionRule } from '@/api/knowledge-base/permissions'
import { rights } from './permissionDraft'
const { t } = useI18n()
const props = defineProps<{ entries: KBPolicy['history']; memberId?: string }>()
const visible = computed(() => props.entries.filter(row =>
  !props.memberId || row.target_id === props.memberId || row.details.affected?.includes(props.memberId)))
function describe(rule: PermissionRule) {
  const names = rights.filter(r => rule.rights & r.value).map(r => t('kbPolicy.' + r.key))
  return [t('kbPolicy.' + rule.mode), ...names].join(' · ')
}
</script>
<style scoped>
.policy-history { color:var(--muted); font-size:13px; overflow-wrap:anywhere; }
article { padding:16px 0; border-bottom:1px solid var(--line); line-height:1.8; }
article div { display:flex; flex-wrap:wrap; gap:8px; justify-content:space-between; margin-bottom:4px; }
b { color:var(--ink); font-weight:550; }
time { font-size:12px; }
p { text-align:center; padding:38px 0; }
</style>
