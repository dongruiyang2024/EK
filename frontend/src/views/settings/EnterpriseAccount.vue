<template>
  <section class="ledger">
    <header>
      <h2>企业账户</h2>
      <span>{{ data?.company.name }}</span>
      <t-button variant="outline" size="small" :loading="busy" @click="load()">刷新</t-button>
    </header>
    <t-alert v-if="error" theme="error" :message="error" />
    <template v-if="data">
      <div class="totals">
        <div>可用余额<strong>{{ yuan(data.available_micro) }}</strong></div>
        <div>处理中<strong>{{ yuan(data.company.held_micro) }}</strong></div>
        <div>账面余额<strong>{{ yuan(data.company.balance_micro) }}</strong></div>
      </div>
      <h3>账户流水</h3>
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
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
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
onMounted(() => load())
</script>

<style scoped>
.ledger { color: var(--td-text-color-primary); font-size: 13px; font-variant-numeric: tabular-nums; min-width: 0; }
header { display: flex; align-items: center; gap: 12px; margin-bottom: 20px; }
header span, small, th, .totals { color: var(--td-text-color-secondary); }
header span { margin-right: auto; }
h2, h3 { font-weight: 600; margin: 0; }
h2 { font-size: 18px; }
h3 { font-size: 14px; margin: 24px 0 12px; }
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
