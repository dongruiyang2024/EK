<template>
  <section class="ledger">
    <header>
      <h2>企业账户</h2>
      <span>{{ data?.company.name }}</span>
      <t-button variant="outline" size="small" :loading="busy" @click="refresh">刷新</t-button>
    </header>
    <t-alert v-if="error" theme="error" :message="error" />
    <template v-if="data">
      <div class="totals">
        <div>可用余额<strong>{{ yuan(data.available_micro) }}</strong></div>
        <div>处理中<strong>{{ yuan(data.company.held_micro) }}</strong></div>
        <div>账面余额<strong>{{ yuan(data.company.balance_micro) }}</strong></div>
      </div>
      <nav>
        <button :aria-pressed="tab==='ledger'" @click="tab='ledger'">账户流水</button>
        <button :aria-pressed="tab==='calls'" @click="tab='calls'; loadCalls()">用量明细</button>
      </nav>
      <template v-if="tab==='ledger'">
      <div class="scroll">
        <table>
          <thead><tr><th>入账时间</th><th>类型</th><th>流水号 / 调用号</th><th>发生额（元）</th><th>余额（元）</th></tr></thead>
          <tbody>
            <tr v-for="row in data.entries" :key="row.id">
              <td>{{ date(row.created_at) }}<small>#{{ row.id }}</small></td>
              <td>{{ row.kind === 'deposit' ? '对公充值' : row.kind === 'usage' ? '模型消费' : '冲正 #' + row.reversal_of }}</td>
              <td>{{ row.bank_serial || row.call_id || '—' }}<small v-if="row.received_at">到账 {{ date(row.received_at) }}</small></td>
              <td :class="{ credit: row.kind === 'deposit' }">{{ yuan(row.amount_micro) }}</td>
              <td>{{ yuan(row.balance_micro) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <t-empty v-if="!data.entries.length" description="暂无流水" />
      <t-button v-if="data.entries.length === 50" variant="text" :disabled="busy" @click="load(data.entries[49].id)">更早记录</t-button>
      </template>
      <template v-else>
        <form @submit.prevent="loadCalls()">
          <input type="date" v-model="filters.start" aria-label="开始日期" />
          <input type="date" v-model="filters.end" aria-label="结束日期" />
          <input v-model.trim="filters.space" placeholder="空间 ID" />
          <input v-model.trim="filters.initiator" placeholder="成员 ID / system" />
          <select v-model="filters.purpose" aria-label="用途">
            <option value="">全部用途</option>
            <option v-for="(label,key) in purposes" :key="key" :value="key">{{ label }}</option>
          </select>
          <input v-model.trim="filters.operation_id" placeholder="业务操作号" />
          <t-button type="submit" size="small" :loading="querying">查询</t-button>
          <t-button variant="text" size="small" :disabled="querying" @click="filters=empty(); loadCalls()">重置</t-button>
        </form>
        <t-alert v-if="queryError" theme="error" :message="queryError" />
        <t-empty v-else-if="!querying && !calls.length" description="暂无调用" />
        <details v-for="[operation,rows] in groups" :key="operation">
          <summary>{{ date(rows[0].created_at) }} · 空间 {{ rows[0].space }} · {{ rows[0].initiator === 'system' ? '系统任务' : rows[0].initiator }}
            <span>{{ rows.length }} 次调用 · 本页已结 {{ subtotal(rows) }}</span>
            <small>{{ operation }}</small>
          </summary>
          <div class="scroll">
            <table>
              <thead><tr><th>时间 / 模型</th><th>用途 / 费率版本</th><th>输入 / 输出 Token</th><th>单价（元 / 百万 Token）</th><th>金额 / 状态</th></tr></thead>
              <tbody>
                <tr v-for="call in rows" :key="call.id">
                  <td>{{ date(call.created_at) }}<small>{{ call.model }}</small><small>{{ call.call_id }}</small></td>
                  <td>{{ purposes[call.purpose] || call.purpose }}<small>{{ call.version }}</small></td>
                  <td>{{ call.input_tokens ?? '—' }} / {{ call.output_tokens ?? '—' }}</td>
                  <td>{{ yuan(call.input_price) }} / {{ yuan(call.output_price) }}</td>
                  <td>{{ call.charge_micro == null ? '占用 ' + yuan(call.reserved_micro) : yuan(call.charge_micro) }}<small>{{ states[call.state] }}</small></td>
                </tr>
              </tbody>
            </table>
          </div>
        </details>
        <t-button v-if="calls.length===50" variant="text" :disabled="querying" @click="loadCalls(calls[49].id)">更早记录</t-button>
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { get } from '@/utils/request'

interface Account {
  company: { name: string; balance_micro: string; held_micro: string }
  available_micro: string
  entries: {
    id: number; kind: string; created_at: string; bank_serial: string; call_id: string
    amount_micro: string; balance_micro: string; reversal_of: number; received_at: string
  }[]
}
const error = ref('')
const busy = ref(false)
const data = ref<Account>()
const date = (value: string) => new Date(value).toLocaleString('zh-CN', { hour12: false })
function yuan(value: string) {
  const parts = value.replace('-', '').padStart(7, '0')
  const whole = parts.slice(0, -6).replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return (value.startsWith('-') ? '−' : '') + '¥' + whole + '.' + parts.slice(-6).replace(/0+$/, '').padEnd(2, '0')
}
async function load(before = 0) {
  busy.value = true
  error.value = ''
  try {
    const res = await get<{ data: Account }>('/api/v1/system/admin/ek/account', { params: { before } })
    data.value = res.data
  } catch (e) {
    error.value = (e as Error).message || '账户查询失败'
    data.value = undefined
  } finally {
    busy.value = false
  }
}
interface Call {
  id: number; operation_id: string; call_id: string; created_at: string; space: string; initiator: string
  model: string; purpose: string; version: string; state: string; input_tokens?: number; output_tokens?: number
  input_price: string; output_price: string; reserved_micro: string; charge_micro?: string
}
const purposes: Record<string, string> = {
  knowledge_qa: '知识问答', query_rewrite: '问题改写', query_embedding: '问题向量化', session_title: '会话标题',
  index: '文档向量化', document_summary: '摘要', document_auto_tag: '自动标签', question_generation: '问题生成',
}
const states: Record<string, string> = { processing: '处理中', review: '待核对', settled: '已结算', released: '已释放' }
const empty = () => ({ start: '', end: '', space: '', initiator: '', purpose: '', operation_id: '' })
const tab = ref('ledger')
const filters = ref(empty())
const calls = ref<Call[]>([])
const querying = ref(false)
const queryError = ref('')
const groups = computed(() => {
  const grouped = new Map<string, Call[]>()
  for (const row of calls.value) {
    if (!grouped.has(row.operation_id)) grouped.set(row.operation_id, [])
    grouped.get(row.operation_id)!.push(row)
  }
  return [...grouped]
})
const subtotal = (rows: Call[]) => yuan(rows.reduce((amount, row) => amount + BigInt(row.charge_micro ?? 0), BigInt(0)).toString())
async function loadCalls(before = 0) {
  if (querying.value) return
  querying.value = true
  queryError.value = ''
  calls.value = []
  try {
    const { start, end, ...params } = filters.value
    const from = start ? new Date(start + 'T00:00:00').toISOString() : undefined
    const to = end ? new Date(end + 'T24:00:00').toISOString() : undefined
    const res = await get<{ data: Call[] }>('/api/v1/system/admin/ek/calls', { params: { ...params, from, to, before } })
    calls.value = res.data
  } catch (e) {
    queryError.value = (e as Error).message || '明细查询失败'
  } finally {
    querying.value = false
  }
}
function refresh() {
  load()
  if (tab.value === 'calls') loadCalls()
}
onMounted(refresh)
</script>

<style scoped>
.ledger { color: var(--td-text-color-primary); font-size: 13px; font-variant-numeric: tabular-nums; min-width: 0; }
header { display: flex; align-items: center; gap: 12px; margin-bottom: 20px; }
header span, small, th, .totals { color: var(--td-text-color-secondary); }
header span { margin-right: auto; }
h2 { font-weight: 600; margin: 0; }
h2 { font-size: 18px; }
nav { display: flex; gap: 24px; margin: 18px 0 14px; border-bottom: 1px solid var(--td-component-stroke); }
button { background: transparent; border: 0; color: inherit; font: inherit; cursor: pointer; padding: 12px 0; }
button[aria-pressed=true] { color: #535dcc; border-bottom: 2px solid currentColor; }
form { display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-bottom:16px; }
input,select { background:transparent; color: inherit; font:inherit; border:1px solid var(--td-component-stroke); padding:5px 8px; border-radius:6px; max-width:140px; }
details { border:1px solid var(--td-component-stroke); border-radius:8px; margin:10px 0; }
summary { padding:14px; cursor:pointer; overflow-wrap:anywhere; }
summary span { float:right; color:var(--td-text-color-secondary); }
summary small { padding-left:16px; }
.totals { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); border: 1px solid var(--td-component-stroke); border-radius: 9px; padding: 16px 0; }
.totals div { padding: 0 18px; overflow-wrap:anywhere; }
.totals div + div { border-left: 1px solid var(--td-component-stroke); }
strong { display: block; color:var(--td-text-color-primary); font-size: 20px; margin-top: 8px; }
.totals div:first-child strong { color: #535dcc; }
.scroll { overflow: auto; }
table { width: 100%; border-collapse: collapse; white-space: nowrap; }
td, th { padding: 12px; text-align: left; font-weight: 400; border-bottom: 1px solid var(--td-component-stroke); }
th { background: var(--td-bg-color-secondarycontainer); }
td:nth-last-child(-n+2), th:nth-last-child(-n+2) { text-align: right; }
small { display: block; margin-top: 4px; font-size: 12px; }
.credit { color: #098361; }
@media (max-width: 680px) { .totals { grid-template-columns: 1fr; gap: 14px; } }
</style>
