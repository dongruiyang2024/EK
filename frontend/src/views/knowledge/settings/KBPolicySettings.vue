<template>
  <section class="policy">
    <div class="bar heading">
      <h3>{{ t('kbPolicy.title') }} <span class="badge pending">{{ t('kbPolicy.documentsOnly') }}</span></h3>
      <button class="plain" @click="historyOpen = !historyOpen">
        <t-icon :name="historyOpen ? 'usergroup' : 'history'" />
        {{ historyOpen ? t('kbPolicy.members') : t('kbPolicy.changes') }}
      </button>
    </div>
    <div v-if="loading" class="empty" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="!policy" class="empty" role="alert">
      {{ t('kbPolicy.failed') }}
      <button @click="load">{{ t('common.retry') }}</button>
    </div>
    <KBPolicyHistory v-else-if="historyOpen" :entries="policy.history" />
    <template v-else>
      <div class="bar defaults">
        <strong><t-icon name="usergroup" /> {{ t('kbPolicy.default') }}</strong>
        <span>{{ labels(policy.defaults) }}</span>
        <button @click="open(null, true)"><t-icon name="setting" />{{ t('common.edit') }}</button>
      </div>
      <div class="bar filters">
        <nav>
          <button v-for="s in filters" :key="s" :aria-pressed="filter === s" @click="filter = s">
            {{ s === 'all' ? t('kbPolicy.members') : t('kbPolicy.' + s) }}
            <span>{{ count(s) }}</span>
          </button>
        </nav>
        <label class="find"><t-icon name="search" /><input v-model.trim="query" type="search" :aria-label="t('kbPolicy.find')" :placeholder="t('kbPolicy.find')" /></label>
      </div>
      <div class="matrix">
        <div class="row columns">
          <span>{{ t('kbPolicy.members') }}</span><span>{{ t('kbPolicy.source') }}</span>
          <span v-for="item in rights" :key="item.key">{{ t('kbPolicy.' + item.key) }}</span>
        </div>
        <div v-for="m in filtered" :key="m.id" class="row">
          <button class="person" @click="open(m)">
            <i>{{ m.name.slice(0, 1) }}</i>
            <span><b :title="m.name">{{ m.name }}</b><small>{{ role(m) }}{{ m.self ? ' · ' + t('common.me') : '' }}</small></span>
          </button>
          <span class="badge" :class="m.rule.mode">{{ t('kbPolicy.' + m.rule.mode) }}</span>
          <span v-for="item in rights" :key="item.key" class="mark" :aria-label="t('kbPolicy.' + item.key) + ' ' + status(m.effective, item.value)">
            <t-icon v-if="m.effective & item.value" name="check" /><span v-else>–</span>
          </span>
          <span class="summary">{{ labels(m.effective) }}</span>
          <div class="actions">
            <button class="plain" @click="open(m)">{{ t('kbPolicy.preview') }}</button>
            <button :disabled="m.self" @click="open(m, true)">{{ t('common.edit') }}</button>
          </div>
        </div>
        <div v-if="!filtered.length" class="empty">
          {{ t('common.noResult') }} <button @click="filter = 'all'; query = ''">{{ t('common.clear') }}</button>
        </div>
      </div>
      <details class="help"><summary>{{ t('kbPolicy.help') }}</summary>
        <p>{{ t('kbPolicy.dependencies') }}</p><p>{{ t('kbPolicy.inheritance') }}</p><p>{{ t('kbPolicy.sampleOnly') }}</p>
      </details>
    </template>
    <dialog ref="sheet" class="drawer" :aria-label="t('kbPolicy.title')" @keydown.esc.stop @cancel.prevent="escape"
      @click="onSheetClick" @close="onClose">
      <template v-if="policy">
        <header>
          <div class="bar">
            <div v-if="member" class="chooser">
              <button class="person" :disabled="editing" :aria-expanded="picker" :aria-label="t('kbPolicy.switch') + ' ' + member.name" @click="togglePicker">
                <i>{{ member.name.slice(0,1) }}</i><b>{{ member.name }}</b><span class="badge">{{ role(member) }}</span>
                <t-icon v-if="!editing" name="chevron-down" />
              </button>
              <div v-if="picker" class="menu">
                <label class="find"><t-icon name="search" /><input ref="search" v-model.trim="find" type="search" :placeholder="t('kbPolicy.find')"
                  :aria-label="t('kbPolicy.find')" @keydown.down.prevent="step(1)" @keydown.up.prevent="step(-1)" @keydown.enter.prevent="choose(options[cursor])" /></label>
                <div class="options">
                  <button v-for="(m, i) in options" :key="m.id" class="person" :class="{ pointed: cursor === i }" @click="choose(m)">
                    <i>{{ m.name.slice(0,1) }}</i><b>{{ m.name }}</b><small>{{ role(m) }}</small>
                    <t-icon v-if="m.id === member.id" name="check" />
                  </button>
                  <div v-if="!options.length" class="empty">{{ t('common.noResult') }}</div>
                </div>
              </div>
            </div>
            <h3 v-else>{{ t('kbPolicy.default') }}</h3>
            <div class="actions">
              <template v-if="!editing">
                <button class="icon" :aria-label="t('kbPolicy.previous')" :disabled="index <= 0" @click="choose(policy.members[index-1])"><t-icon name="chevron-left" /></button>
                <button class="icon" :aria-label="t('kbPolicy.next')" :disabled="index >= policy.members.length-1" @click="choose(policy.members[index+1])"><t-icon name="chevron-right" /></button>
              </template>
              <button class="icon" :aria-label="t('common.close')" :disabled="saving" @click="sheet?.close()"><t-icon name="close" /></button>
            </div>
          </div>
          <div class="meta"><t-icon name="book-open" />{{ kbName }} <span class="badge pending">{{ t('kbPolicy.documentsOnly') }}</span></div>
          <div class="bar">
            <div v-if="error" role="alert" class="warning">{{ error }}</div>
            <div v-else-if="editing && notice" role="status" :class="{warning: invalid || removed}">{{ notice }}</div>
            <div v-else class="meta">
              <span v-if="member">{{ t('kbPolicy.source') }} <b>{{ t('kbPolicy.' + (editing ? mode : member.rule.mode)) }}</b></span>
              <span>{{ editing ? t('kbPolicy.selected') : t('kbPolicy.granted') }} <b>{{ rights.filter(x => x.value & mask).length }} / 5</b></span>
            </div>
            <div class="actions">
              <template v-if="editing">
                <button :disabled="saving" @click="cancel">{{ t('common.cancel') }}</button>
                <button v-if="stale" @click="reload">{{ t('common.refresh') }}</button>
                <button v-else class="primary" :disabled="saving || invalid || !changed" @click="save">{{ saving ? t('common.loading') : t('kbPolicy.save') }}</button>
              </template>
              <button v-else-if="!member?.self" @click="edit"><t-icon name="edit" />{{ t('kbPolicy.adjust') }}</button>
            </div>
          </div>
        </header>
        <div class="body" ref="body">
          <template v-if="editing">
            <section v-if="member">
              <h4>{{ t('kbPolicy.source') }}</h4>
              <div class="modes">
                <button v-for="s in modes" :key="s" :class="s" :aria-pressed="mode === s" :disabled="saving || stale" @click="mode = s; error = ''">
                  <t-icon :name="s === 'fixed' ? 'setting' : s === 'deny' ? 'stop-circle' : 'usergroup'" />
                  {{ t('kbPolicy.' + s) }}
                </button>
              </div>
            </section>
            <section>
              <div class="bar"><h4>{{ t('kbPolicy.settings') }}</h4><small v-if="restriction">{{ restriction }}</small></div>
              <div class="settings-list">
                <label v-for="item in rights" :key="item.key">
                  <t-icon :name="item.icon" />{{ t('kbPolicy.' + item.key) }}
                  <input type="checkbox" role="switch" :checked="!!(item.value & mask)" :aria-label="t('kbPolicy.' + item.key)"
                    :disabled="saving || stale || !editable || !(item.value & allowed)" @change="draft = toggleRight(draft, item.value); error = ''" />
                </label>
              </div>
            </section>
          </template>
          <template v-else-if="member">
            <section>
              <div class="grants">
                <div v-for="item in rights" :key="item.key">
                  <span><t-icon :name="item.icon" />{{ t('kbPolicy.' + item.key) }}</span>
                  <b :class="{ yes: mask & item.value }">{{ status(mask, item.value) }}</b>
                </div>
              </div>
            </section>
            <section class="sample">
              <nav><button v-for="v in views" :key="v" :aria-pressed="view === v" @click="view = v; expanded = false">{{ t('kbPolicy.' + v) }}</button></nav>
              <div v-if="view === 'sample'" class="conversation">
                <p class="question">{{ t('kbPolicy.question') }}</p>
                <p v-if="mask & ASK">{{ t('kbPolicy.answer') }}
                  <button v-if="mask & READ" class="plain" :aria-expanded="expanded" @click="expanded = !expanded">[1] {{ t('kbPolicy.citation') }} <t-icon name="chevron-down" /></button>
                  <span v-else>[1]</span>
                </p>
                <p v-else><t-icon name="lock-on" /> {{ t('kbPolicy.hidden') }}</p>
                <p v-if="expanded && mask & ASK && mask & READ" class="excerpt">{{ t('kbPolicy.answer') }}</p>
              </div>
              <KBPolicyHistory v-if="view === 'changes'" :entries="policy.history" :member-id="member.id" />
              <div v-if="view === 'files'" class="excerpt">
                <template v-if="mask & READ"><b>{{ t('kbPolicy.citation') }}</b><p>{{ t('kbPolicy.answer') }}</p></template>
                <span v-else>{{ t('kbPolicy.noRead') }}</span>
              </div>
            </section>
          </template>
        </div>
      </template>
    </dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { getKBPolicy, saveKBPolicy, type KBPolicy, type PolicyMember, type PermissionRule } from '@/api/knowledge-base/permissions'
import { ASK, READ, EDIT, DOWNLOAD, MANAGE, affectedMembers, draftRights, rights, toggleRight } from './permissionDraft'
import KBPolicyHistory from './KBPolicyHistory.vue'

const props = defineProps<{ kbId: string; kbName: string }>()
const { t } = useI18n()
const modes = ['inherit', 'fixed', 'deny'] as const
const filters = ['all', ...modes] as const
const views = ['sample', 'files', 'changes'] as const
const filter = ref<typeof filters[number]>('all')
const view = ref<typeof views[number]>('sample')
const query = ref('')
const historyOpen = ref(false)
const policy = ref<KBPolicy>()
const loading = ref(true)
const sheet = ref<HTMLDialogElement>()
const body = ref<HTMLElement>()
const search = ref<HTMLInputElement>()
const picker = ref(false)
const find = ref('')
const cursor = ref(0)
const memberId = ref<string>()
const editing = ref(false)
const direct = ref(false)
const expanded = ref(false)
const mode = ref<PermissionRule['mode']>('fixed')
const draft = ref(0)
const saving = ref(false)
const stale = ref(false)
const error = ref('')

const members = computed(() => policy.value?.members ?? [])
const index = computed(() => members.value.findIndex(m => m.id === memberId.value))
const member = computed<PolicyMember | undefined>(() => members.value[index.value])
const count = (key: string) => members.value.filter(m => key === 'all' || m.rule.mode === key).length
const matches = (m: PolicyMember, q: string) => m.name.toLowerCase().includes(q.toLowerCase())
const filtered = computed(() => members.value.filter(m => (filter.value === 'all' || m.rule.mode === filter.value) && matches(m, query.value)))
const options = computed(() => members.value.filter(m => matches(m, find.value)))
const role = (m: PolicyMember) => t('tenantMember.role.' + m.role)
const status = (mask: number, flag: number) => mask & flag ? t('kbPolicy.granted') : t('kbPolicy.off')
const labels = (mask: number) => rights.filter(r => r.value & mask).map(r => t('kbPolicy.' + r.key)).join(' · ') || '—'

watch(find, () => { cursor.value = 0 })
async function togglePicker() {
  picker.value = !picker.value
  if (!picker.value) return
  find.value = ''
  await nextTick()
  cursor.value = index.value
  search.value?.focus()
  revealOption()
}
function revealOption() {
  nextTick(() => sheet.value?.querySelector('.pointed')?.scrollIntoView({ block: 'nearest' }))
}
function step(n: number) {
  cursor.value = Math.max(0, Math.min(options.value.length - 1, cursor.value + n))
  revealOption()
}
function choose(m?: PolicyMember) {
  if (!m || editing.value) return
  memberId.value = m.id
  expanded.value = picker.value = false
  if (body.value) body.value.scrollTop = 0
}
function onSheetClick(e: MouseEvent) {
  if (!(e.target as Element).closest('.chooser')) picker.value = false
  if (!saving.value && e.target === sheet.value && e.clientX < sheet.value.getBoundingClientRect().left) sheet.value.close()
}
function open(m: PolicyMember | null, editNow = false) {
  memberId.value = m?.id
  direct.value = editNow
  view.value = 'sample'
  expanded.value = editing.value = picker.value = false
  error.value = ''
  if (editNow) edit()
  sheet.value?.showModal()
  if (body.value) body.value.scrollTop = 0
}
function edit() {
  if (!policy.value || member.value?.self) return
  mode.value = member.value?.rule.mode ?? 'default'
  draft.value = member.value?.effective ?? policy.value.defaults
  editing.value = true
  picker.value = false
  stale.value = false
  error.value = ''
}
function cancel() {
  if (stale.value) return reload()
  if (direct.value) sheet.value?.close()
  editing.value = false
  error.value = ''
}
function onClose() {
  picker.value = false
  if (stale.value) reload()
}
function escape() {
  if (picker.value) picker.value = false
  else if (saving.value) return
  else if (editing.value) cancel()
  else sheet.value?.close()
}

const editable = computed(() => mode.value === 'fixed' || mode.value === 'default')
const allowed = computed(() => member.value?.allowed ?? (ASK | READ | DOWNLOAD | EDIT))
const rule = computed<PermissionRule>(() => ({ mode: mode.value, rights: editable.value ? draft.value : 0 }))
const mask = computed(() => editing.value ? draftRights(rule.value, policy.value?.defaults ?? 0, member.value) : member.value?.effective ?? 0)
const restriction = computed(() => {
  if (!editable.value || allowed.value & MANAGE) return ''
  if (!member.value) return t('kbPolicy.individual')
  return allowed.value === (ASK | READ) ? t('kbPolicy.viewerLimit') : t('kbPolicy.noManage')
})
const invalid = computed(() => mode.value === 'fixed' && !draft.value)
const changed = computed(() => {
  const prev = member.value?.rule ?? { mode: 'default', rights: policy.value?.defaults }
  return prev.mode !== rule.value.mode || prev.rights !== rule.value.rights
})
const removed = computed(() => (member.value?.effective ?? policy.value?.defaults ?? 0) & ~mask.value)
const notice = computed(() => {
  if (invalid.value) return t('kbPolicy.invalid')
  if (!changed.value) return ''
  const text: string[] = []
  if (!member.value) {
    const people = affectedMembers(members.value, mask.value)
    text.push(t('kbPolicy.impact', { n: people.length }))
    if (people.length <= 3) text.push(...people.map(m => m.name))
    if (!people.length) return text.join(' · ')
  }
  if (removed.value & ASK) text.push(t('kbPolicy.loseAsk'))
  else if (removed.value & READ && mask.value & ASK) text.push(t('kbPolicy.loseRead'))
  if (removed.value & MANAGE) text.push(t('kbPolicy.loseManage'))
  return text.join(' · ')
})

async function load() {
  loading.value = !policy.value
  try {
    policy.value = (await getKBPolicy(props.kbId)).data
  } catch {
    policy.value = undefined
    sheet.value?.close()
  } finally {
    loading.value = false
  }
}
function reload() {
  stale.value = false
  sheet.value?.close()
  return load()
}
async function save() {
  if (saving.value || stale.value || invalid.value || !changed.value || !policy.value) return
  saving.value = true
  error.value = ''
  try {
    await saveKBPolicy(props.kbId, policy.value.revision, memberId.value ?? 'default', rule.value)
    await load()
    if (direct.value || !member.value) sheet.value?.close()
    editing.value = expanded.value = false
    if (policy.value && !sheet.value?.open) MessagePlugin.success(t('common.saveSuccess'))
  } catch (e) {
    const failure = e as { status?: number; message?: string }
    if (failure.status === 403 || failure.status === 401) {
      policy.value = undefined
      sheet.value?.close()
      return
    }
    stale.value = failure.status === 409
    error.value = stale.value ? t('kbPolicy.stale') : failure.message || t('common.saveFailed')
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>

<style scoped lang="less">
.policy {
  --ink: #182438; --muted: #607390; --line: #e3e9f3; --paper: #fff; --pale: #f6f8fb;
  --accent: #4756c9; --tint: #f2f4ff; --ok: #008567; --risk: #c53b49; --back: #f1f3f6;
  color:var(--ink); font-size:13px; line-height:1.55; container-type:inline-size;
  html[theme-mode="dark"] & {
    --ink:#e1e6f2; --muted:#a2b0c9; --line:#374157; --paper:#202734; --pale:#283246;
    --accent:#aab4ff; --tint:#303b63; --ok:#5ad2af; --risk:#ff8996; --back:#151b27;
  }
  *, *::before, *::after { box-sizing:border-box }
  h3,h4,p { margin:0 }
  h3 { font-size:18px; font-weight:600 }
  h4 { font-size:14px; font-weight:600 }
  b,strong { font-weight:550 }
  button,input { font:inherit; color:inherit; background:transparent; border:0; padding:0; min-width:0 }
  button { display:inline-flex; align-items:center; justify-content:center; gap:5px; cursor:pointer; min-height:30px;
    border:1px solid var(--line); border-radius:7px; padding:4px 10px; font-size:12px; font-weight:500; white-space:nowrap;
    &:hover:enabled { background:var(--pale); border-color:var(--muted) }
    &:disabled { cursor:default; opacity:.5 }
    &.primary { background:#5363db; color:white; border-color:transparent }
    &.primary:hover:enabled { background:#404fc5; border-color:transparent }
    &.plain, &.icon, &.person { border-color:transparent; padding-inline:4px }
    &.plain { color:var(--accent) }
    &.icon { width:32px; font-size:16px; color:var(--muted) }
    &.plain:hover, &.icon:hover, &.person:hover { border-color:transparent }
  }
  button:focus-visible, input:focus-visible, summary:focus-visible { outline:2px solid var(--accent); outline-offset:2px }
  .bar,.actions,.meta,.find,.grants span,label { display:flex; align-items:center; gap:8px }
  .bar { justify-content:space-between; gap:12px }
  .actions { flex-shrink:0; justify-content:flex-end; gap:5px }
  .heading { margin:0 42px 17px 0; h3 { display:flex; align-items:center; flex-wrap:wrap; gap:10px } }
  .badge { display:inline-block; width:fit-content; font-weight:500; font-size:12px; color:var(--muted); background:var(--back); padding:3px 7px; border-radius:6px }
  .fixed,.pending { background:var(--tint); color:var(--accent) }
  .deny,.warning { color:var(--risk) }
  .badge.deny { background:color-mix(in srgb,var(--risk) 8%,transparent) }
  .defaults { border:1px solid var(--line); border-radius:8px; padding:12px 14px; flex-wrap:wrap;
    strong { display:flex; align-items:center; gap:6px }
    span { flex:1; color:var(--muted) }
  }
  nav { display:flex; gap:18px; overflow:auto; scrollbar-width:none;
    button { padding:0; min-height:48px; border:none; border-bottom:2px solid transparent; border-radius:0; font-size:13px; color:var(--muted) }
    button[aria-pressed="true"] { color:var(--accent); border-color:currentColor }
    button span { padding:0 5px; background:var(--pale); font-size:12px; border-radius:5px }
  }
  .filters { margin-top:10px }
  .find { border:1px solid var(--line); border-radius:8px; color:var(--muted); padding:0 10px; height:32px; width:156px;
    input { width:100%; color:var(--ink); outline:none }
    &:focus-within { border-color:var(--accent) }
  }
  .matrix,.settings-list,.grants,.conversation,.excerpt { border:1px solid var(--line); border-radius:8px; overflow:hidden }
  .matrix { margin-top:5px }
  .row { display:grid; grid-template-columns:minmax(98px,1.95fr) minmax(74px,1.35fr) repeat(5,minmax(60px,1fr)) 106px;
    align-items:center; text-align:center; padding:6px 10px; font-size:12px; min-height:56px; overflow-wrap:anywhere;
    + .row { border-top:1px solid var(--line) }
    &:hover { background:var(--pale) }
    .badge { margin:auto }
    .person { padding-block:0 }
    &.columns { background:var(--pale); color:var(--muted); min-height:38px; font-weight:500 }
    &.columns span:first-child { text-align:left; padding-left:6px }
    .mark { color:var(--line); display:flex; justify-content:center; align-items:center }
    .mark :deep(svg) { color:var(--accent); background:var(--tint); padding:4px; width:21px; height:21px; border-radius:50% }
    .summary { display:none }
  }
  .person { max-width:100%; display:flex; justify-content:flex-start; gap:9px; text-align:left; color:var(--ink);
    i { display:grid; place-items:center; flex:none; width:32px; height:32px; border-radius:50%; background:var(--tint); color:var(--accent); font-size:14px; font-weight:550; font-style:normal }
    span { min-width:0 }
    b { display:block; font-size:14px; text-overflow:ellipsis; overflow:hidden; white-space:nowrap }
    small { display:block }
    &:disabled { opacity:1 }
  }
  .row:nth-child(3n) i { color:var(--ok); background:color-mix(in srgb,var(--ok) 9%,transparent) }
  small,.meta,.help { font-size:12px; color:var(--muted) }
  .help { margin:16px 0; summary { cursor:pointer } p { margin-top:8px } }
  .empty { padding:36px 0; text-align:center; color:var(--muted); button { margin-left:10px } }
  .drawer { position:fixed; margin:0; inset:0 0 0 auto; width:75vw; max-width:none; height:100dvh; max-height:none; padding:0;
    color:var(--ink); background:var(--back); border:none; font-size:13px; line-height:1.6; overflow:hidden;
    &[open] { display:flex; flex-direction:column }
    &::backdrop { background:rgba(15,23,42,.23) }
  }
  header { position:relative; background:var(--paper); padding:16px 24px; border-radius:0 0 8px 8px; z-index:2;
    >.meta { margin:9px 0 14px }
    .meta { flex-wrap:wrap; span { white-space:nowrap } b { color:var(--ink); margin:0 12px 0 4px } }
    .bar { overflow-wrap:anywhere }
  }
  .chooser { min-width:0; position:relative; flex:1; >.person b { font-size:20px } .badge { flex:none } }
  .menu { position:absolute; top:calc(100% + 6px); width:min(306px,calc(100vw - 32px)); padding:6px;
    background:var(--paper); border:1px solid var(--line); border-radius:10px; box-shadow:0 8px 28px #10213e20;
    .find { width:100%; border:none; border-radius:0; border-bottom:1px solid var(--line); margin-bottom:6px }
    .options { max-height:min(380px,calc(100dvh - 150px)); overflow:auto }
    .person { width:100%; padding:6px 10px; b { flex:1 } }
    .pointed { background:var(--tint); color:var(--accent) }
  }
  .body { padding:8px; display:flex; flex-direction:column; gap:8px; flex:1; overflow:auto; overscroll-behavior:contain;
    section { flex:none; padding:18px 24px; border-radius:8px; background:var(--paper) }
    section:last-child { flex:1 }
  }
  .settings-list,.modes { margin-top:12px }
  .modes { display:flex; gap:10px;
    button { flex:1; min-height:44px; font-size:13px; background:transparent; color:var(--ink); white-space:normal }
    button[aria-pressed="true"] { color:var(--accent); border-color:currentColor; background:var(--tint) }
    .deny[aria-pressed="true"] { color:var(--risk); background:color-mix(in srgb,var(--risk) 6%,transparent) }
  }
  .settings-list label { cursor:pointer; height:52px; padding:0 16px; gap:12px;
    + label { border-top:1px solid var(--line) }
    &:has(:disabled) { cursor:default; color:var(--muted) }
    &:hover:has(:enabled) { background:var(--pale) }
    input { margin:0 0 0 auto; cursor:inherit; appearance:none; border-radius:18px; width:34px; height:19px; padding:2px; background:#acb9cc }
    input:before { display:block; content:''; background:white; width:15px; height:15px; border-radius:50%; transition:transform .16s }
    input:checked { background:#5363db }
    input:checked:before { transform:translateX(15px) }
    input:disabled { opacity:.47 }
  }
  .grants { display:grid; grid-template-columns:repeat(5,1fr);
    div { padding:14px; color:var(--muted); overflow-wrap:anywhere }
    div+div { border-left:1px solid var(--line) }
    b { display:block; margin-top:6px; font-size:16px }
    .yes { color:var(--ok) }
  }
  .sample nav { border-bottom:1px solid var(--line); margin-top:-12px }
  .conversation,.excerpt { padding:18px; margin-top:18px; line-height:1.9 }
  .question { margin:0 0 22px auto; width:fit-content; background:var(--tint); padding:9px 14px; border-radius:12px 2px 12px 12px }
  @container (max-width: 640px) {
    .heading { margin-right:0 }
    .filters { display:block; .find { width:100%; margin:8px 0 14px } }
    nav { gap:12px }
    .row.columns,.row .mark { display:none }
    .row { grid-template-columns:minmax(0,1fr) auto auto; padding-block:11px; gap:6px; text-align:left }
    .row .actions { grid-area:1/3 }
    .row .summary { display:block; grid-column:1/-1; padding-left:5px; color:var(--muted) }
    .defaults { gap:8px; span { flex-basis:100%; order:3 } }
  }
  @container (max-width: 365px) {
    .row { grid-template-columns:minmax(0,1fr) auto }
    .row .actions { grid-area:1/2 }
    .row .badge { grid-area:2/1; margin:0 0 0 5px }
    .row .summary { text-align:right; grid-area:2/2; max-width:162px; font-size:11px }
    .filters button { font-size:12px; gap:2px }
    .filters nav { gap:9px }
  }
  @media(max-width:960px) {
    .drawer { width:100vw }
    header,.body section { padding:14px }
    .grants div { padding:10px 4px; text-align:center; font-size:12px; span { flex-direction:column } b { font-size:13px } }
  }
  @media(max-width:560px) {
    .chooser >.person b { font-size:16px }
    .bar,.modes { gap:6px }
    .body { padding:5px; gap:5px }
    .modes button { font-size:12px; padding:4px }
    .drawer button { min-height:40px }
    .chooser >.person { gap:5px }
    .actions { gap:2px }
    .meta { gap:4px }
    .grants { grid-template-columns:repeat(5,minmax(0,1fr)) }
  }
}
</style>

<style lang="less">
@media (max-width:740px) {
  .settings-modal-shell.kb-policy-preview {
    padding:0;
    .settings-modal { height:100dvh; max-height:100dvh; border-radius:0 }
    .settings-container { flex-direction:column }
    .settings-sidebar { width:100%; border:0 }
    .sidebar-header { padding:12px 16px }
    .settings-nav { display:flex; flex:auto; overflow-x:auto; gap:4px; padding:6px 10px }
    .nav-group-title { display:none }
    .nav-item { flex:none; margin:0; padding:8px 10px }
    .settings-content .content-wrapper { padding:14px 12px }
    .settings-footer { padding:10px 12px }
    .close-btn { top:8px; right:10px }
  }
}
</style>
