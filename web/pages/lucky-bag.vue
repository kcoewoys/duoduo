<script setup lang="ts">
import type { QueueItem } from '~/components/QueueCard.vue'
import { copyClaimedText } from '~/utils/clipboard'
import { firstClaimableItem, sameQueue } from '~/utils/queue'

type ApiError = { data?: { error?: { code?: string; message?: string } } }
type QueueEvent = { type: 'published' | 'claimed' | 'expired'; id?: string; item?: QueueItem }
type RecordKind = 'published' | 'used'
type LocalRecord = { body: string; createdAt: string; kind: RecordKind }

const HISTORY_KEY = 'duoduo-lucky-bag-history'
const { deviceId, ready, initialize, api } = useDevice()
const code = ref('')
const items = ref<QueueItem[]>([])
const history = ref<LocalRecord[]>([])
const loading = ref(true)
const publishing = ref(false)
const message = ref('')
const errorMessage = ref('')
const recordsOpen = ref(false)
const tutorialOpen = ref(false)
const recordTab = ref<RecordKind>('published')
const refreshIn = ref(5)
const todayParticipants = ref(0)
let events: EventSource | null = null
let refreshTimer: number | null = null

const validCode = computed(() => /^\d{8,9}$/.test(code.value))
const canPublish = computed(() => validCode.value && !publishing.value)
const activeItems = computed(() => items.value.filter(item => item.status === 'active'))
const nextClaimableItem = computed(() => firstClaimableItem(activeItems.value, deviceId.value))
const filteredHistory = computed(() => history.value.filter(item => item.kind === recordTab.value))
const usedHistory = computed(() => history.value.filter(item => item.kind === 'used').slice(0, 8))

function formatTime(value: string, withYear = false) {
  return new Intl.DateTimeFormat('zh-CN', {
    ...(withYear ? { year: 'numeric' as const } : {}),
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false
  }).format(new Date(value)).replaceAll('/', '/')
}

function saveRecord(body: string, kind: RecordKind, createdAt = new Date().toISOString()) {
  history.value = [{ body, kind, createdAt }, ...history.value].slice(0, 30)
  localStorage.setItem(HISTORY_KEY, JSON.stringify(history.value))
}

function announce(text: string, error = false) {
  message.value = error ? '' : text
  errorMessage.value = error ? text : ''
  window.setTimeout(() => {
    if (message.value === text) message.value = ''
    if (errorMessage.value === text) errorMessage.value = ''
  }, 3000)
}

async function loadQueue(silent = false) {
  if (!ready.value) return
  try {
    const result = await api<{ items: QueueItem[] }>('/api/queue')
    const next = result.items.filter(item => /^\d{8,9}$/.test(item.body.trim())).slice(0, 10)
    if (!sameQueue(items.value, next)) items.value = next
  } catch {
    if (!silent) announce('福袋队列暂时不可用，请稍后重试', true)
  } finally {
    loading.value = false
  }
}

async function loadStats() {
  if (!ready.value) return
  try {
    const result = await api<{ todayParticipants: number }>('/api/stats')
    todayParticipants.value = result.todayParticipants
  } catch { /* 队列仍可正常使用，统计失败时保持为 0 */ }
}

async function publish() {
  if (!canPublish.value) return
  publishing.value = true
  try {
    await initialize()
    const value = code.value
    const result = await api<{ item: QueueItem }>('/api/contents', { method: 'POST', body: { body: value, turnstileToken: '' } })
    if (items.value.length < 10 && !items.value.some(item => item.id === result.item.id)) items.value.push(result.item)
    saveRecord(value, 'published')
    code.value = ''
    announce('发布成功')
    await loadStats()
  } catch (error) {
    const apiError = error as ApiError
    announce(apiError.data?.error?.message || '发布失败，请稍后重试', true)
  } finally {
    publishing.value = false
  }
}

async function claim(item: QueueItem) {
  if (item.claiming || item.status !== 'active' || item.ownerId === deviceId.value) return
  item.claiming = true
  const request = api<{ body: string }>(`/api/contents/${item.id}/claim`, { method: 'POST' })
  const copying = copyClaimedText(request.then(result => result.body))
  void copying.catch(() => {})
  try {
    const result = await request
    saveRecord(result.body, 'used')
    item.status = 'claimed'
    await copying
    announce('已领取并复制福袋码')
    window.setTimeout(() => { items.value = items.value.filter(entry => entry.id !== item.id) }, 1200)
  } catch (error) {
    const apiError = error as ApiError
    if (apiError.data?.error?.code === 'ALREADY_CLAIMED') item.status = 'claimed'
    announce(apiError.data?.error?.message || '领取失败，请稍后重试', true)
  } finally {
    item.claiming = false
  }
}

function openRecords() {
  recordsOpen.value = true
  document.body.style.overflow = 'hidden'
}

function closeRecords() {
  recordsOpen.value = false
  document.body.style.overflow = ''
}

function connectEvents() {
  events = new EventSource('/api/events')
  events.addEventListener('queue', (raw) => {
    const event = JSON.parse((raw as MessageEvent).data) as QueueEvent
    if (event.type === 'published') {
      if (event.item && items.value.length < 10 && !items.value.some(item => item.id === event.item?.id)) items.value.push(event.item)
      void loadStats()
    }
    if (event.type === 'expired' || event.type === 'claimed') items.value = items.value.filter(item => item.id !== event.id)
  })
}

onMounted(async () => {
  try {
    const stored = JSON.parse(localStorage.getItem(HISTORY_KEY) || '[]')
    if (Array.isArray(stored)) history.value = stored.slice(0, 30)
  } catch { localStorage.removeItem(HISTORY_KEY) }
  await initialize()
  await Promise.all([loadQueue(), loadStats()])
  connectEvents()
  refreshTimer = window.setInterval(() => {
    refreshIn.value -= 1
    if (refreshIn.value <= 0) { refreshIn.value = 5; void loadQueue(true) }
  }, 1000)
})

onBeforeUnmount(() => {
  events?.close()
  if (refreshTimer) window.clearInterval(refreshTimer)
  document.body.style.overflow = ''
})
</script>

<template>
  <main class="mx-auto min-h-screen w-full max-w-[446px] px-6 pb-8 pt-3">
    <section class="panel flex min-h-[132px] items-center justify-between px-5 py-4">
      <div>
        <h1 class="text-[25px] font-black tracking-tight">福袋组队</h1>
        <p class="mt-4 text-center text-xs font-bold text-[#9baac1]">今日参与人数</p>
        <p class="mt-1 text-[30px] font-black leading-none tabular-nums text-[#34b875]">{{ todayParticipants.toLocaleString('zh-CN') }}<span class="ml-1 text-sm text-[#71809a]">人</span></p>
      </div>
      <button type="button" class="min-h-[50px] min-w-[84px] rounded-2xl bg-[#299bf3] text-base font-black text-white" @click="tutorialOpen = true">教程</button>
    </section>

    <form class="panel mt-3 flex gap-3 p-3" @submit.prevent="publish">
      <label for="lucky-code" class="sr-only">填写 8 或 9 位福袋码</label>
      <input
        id="lucky-code"
        v-model="code"
        inputmode="numeric"
        maxlength="9"
        pattern="[0-9]{8,9}"
        class="min-w-0 flex-1 rounded-2xl border-2 border-[#9ce5b8] px-4 text-[16px] font-bold placeholder:text-[#8b929d]"
        placeholder="填写 8 或 9 位福袋码"
        :disabled="publishing"
        @input="code = code.replace(/\D/g, '').slice(0, 9)"
      >
      <button type="submit" class="min-h-[52px] min-w-[116px] rounded-2xl bg-[#37cc73] px-4 text-[17px] font-black text-white disabled:bg-[#a7deb9]" :disabled="!canPublish">
        {{ publishing ? '发布中…' : '立即发布' }}
      </button>
    </form>

    <section class="panel mt-3 min-h-[690px] px-3 pb-5 pt-4">
      <div class="flex items-center justify-between border-b border-[#edf0f4] pb-2">
        <h2 class="text-[17px] font-black text-[#18b959]">可用福袋码 {{ activeItems.length }}</h2>
        <span class="rounded-full border border-[#e4e8ee] px-2.5 py-1 text-[11px] font-bold text-[#9aa9be]"><i class="mr-2 inline-block h-1.5 w-1.5 rounded-full bg-[#87efae]" />{{ refreshIn }}s后刷新</span>
      </div>

      <div class="mt-3 grid grid-cols-[90px_1fr] gap-3">
        <button type="button" class="min-h-[46px] rounded-xl border border-[#dfe3e8] bg-[#f7f8fa] text-sm font-black text-[#687185]" @click="openRecords">记录</button>
        <button type="button" class="min-h-[46px] rounded-xl bg-[#20c768] text-base font-black text-white shadow-[0_8px_18px_rgba(32,199,104,0.22)] disabled:bg-[#a7deb9]" :disabled="!nextClaimableItem" @click="nextClaimableItem && claim(nextClaimableItem)">一键领码　ⓘ</button>
      </div>

      <div class="mt-3 space-y-2" aria-live="polite">
        <p v-if="loading" class="rounded-xl bg-[#f7f8fa] p-7 text-center text-sm text-[#9aa4b2]">正在读取福袋码…</p>
        <p v-else-if="activeItems.length === 0" class="rounded-xl bg-[#f7f8fa] p-7 text-center text-sm text-[#9aa4b2]">暂时没有可用福袋码</p>
        <QueueCard v-for="item in activeItems" :key="item.id" :item="item" :own="item.ownerId === deviceId" @claim="claim" />
      </div>

      <div class="mt-7 flex items-center gap-2 text-[17px] font-black text-[#ff3f3f]">
        <span>已使用</span><span class="rounded-lg bg-[#fff1f1] px-2 py-1 text-sm">{{ usedHistory.length ? usedHistory.length : '0' }}</span><span class="text-xs text-[#939db0]">（今日）</span>
      </div>
      <div class="mt-7 space-y-2 border-t border-[#e6e9ee] pt-2">
        <article v-for="record in usedHistory" :key="record.body + record.createdAt" class="flex min-h-[66px] items-center rounded-xl border border-[#e5e8ed] bg-[#f8f9fb] px-3 opacity-70">
          <div><p class="font-mono text-[17px] font-black tracking-[0.12em]">{{ record.body }}</p><p class="mt-1 text-[11px] text-[#aab1bd]">{{ formatTime(record.createdAt) }}</p></div>
          <span class="ml-auto text-sm font-black text-[#20b963]">✓ 已使用</span>
        </article>
      </div>
    </section>

    <footer class="mt-5 border-t border-[#e6ebf1] py-5 text-center text-sm font-bold text-[#687895]">
      <NuxtLink to="/about">关于联系</NuxtLink><NuxtLink to="/notice-group" class="ml-8">活动通知群</NuxtLink>
    </footer>

    <Teleport to="body">
      <div v-if="tutorialOpen" class="fixed inset-0 z-50 flex items-center justify-center bg-[#152238]/45 px-5" @click.self="tutorialOpen = false" @keydown.esc="tutorialOpen = false">
        <section role="dialog" aria-modal="true" aria-labelledby="tutorial-title" class="w-full max-w-[390px] rounded-[24px] bg-white p-5 shadow-2xl">
          <div class="flex items-center justify-between">
            <h2 id="tutorial-title" class="text-xl font-black">抽福袋教程</h2>
            <button type="button" class="h-10 w-10 rounded-full bg-[#f2f5f8] text-xl text-[#71809a]" aria-label="关闭教程" @click="tutorialOpen = false">×</button>
          </div>
          <img src="/images/lucky-bag-tutorial.svg" alt="发布福袋码、领取福袋码并复制使用的教程示意图" class="mt-4 w-full rounded-2xl">
        </section>
      </div>

      <div v-if="recordsOpen" class="fixed inset-0 z-50 flex items-end justify-center bg-[#152238]/35 px-3 sm:items-center" @click.self="closeRecords" @keydown.esc="closeRecords">
        <section role="dialog" aria-modal="true" aria-labelledby="records-title" class="flex max-h-[92vh] w-full max-w-[430px] flex-col rounded-t-[24px] bg-white px-5 pb-5 pt-6 shadow-2xl sm:rounded-[24px]">
          <div class="flex items-start justify-between">
            <div><h2 id="records-title" class="text-[26px] font-medium tracking-tight">我的记录-本机数据</h2><p class="mt-2 text-xs leading-5 text-[#7384a0]">仅保存在本机，最多保留最近 30 条；不会上传到服务器。换设备、清缓存或隐私模式可能丢失。</p></div>
            <time class="ml-3 shrink-0 text-[11px] font-bold text-[#99a8bd]">{{ formatTime(new Date().toISOString()) }}</time>
          </div>

          <div class="mt-4 grid grid-cols-2 gap-2">
            <button type="button" class="min-h-[46px] rounded-2xl border-2 text-base font-black" :class="recordTab === 'published' ? 'border-[#087f70] bg-[#effcf7] text-[#087f70]' : 'border-[#e3e8ef] text-[#657590]'" @click="recordTab = 'published'">我发布的</button>
            <button type="button" class="min-h-[46px] rounded-2xl border-2 text-base font-black" :class="recordTab === 'used' ? 'border-[#087f70] bg-[#effcf7] text-[#087f70]' : 'border-[#e3e8ef] text-[#657590]'" @click="recordTab = 'used'">使用过的</button>
          </div>
          <p class="py-3 text-center text-xs text-[#93a3ba]">中间记录区可上下滑动</p>

          <div class="min-h-[330px] flex-1 space-y-2 overflow-y-auto border-t border-[#e6eaf0] pt-2">
            <article v-for="record in filteredHistory" :key="record.kind + record.body + record.createdAt" class="flex min-h-[62px] items-center rounded-xl border border-[#e5e8ed] bg-[#f8f9fb] px-3">
              <span class="font-mono text-[17px] font-black tracking-[0.12em] text-[#5d6067]">{{ record.body }}</span>
              <time class="ml-auto text-xs text-[#b1b6bf]">{{ formatTime(record.createdAt) }}</time>
            </article>
            <p v-if="filteredHistory.length === 0" class="py-16 text-center text-sm text-[#a3adbb]">暂无记录</p>
          </div>

          <div class="border-t border-[#e7ebf1] pt-4">
            <button type="button" class="mx-auto block min-h-[50px] w-[55%] rounded-2xl bg-[#20c768] text-lg font-black text-white" @click="closeRecords">关闭</button>
          </div>
        </section>
      </div>
    </Teleport>

    <div class="pointer-events-none fixed inset-x-0 bottom-6 z-[60] mx-auto w-[calc(100%-2.5rem)] max-w-[390px]" aria-live="assertive">
      <p v-if="message" class="rounded-2xl bg-[#152238] px-4 py-3 text-center text-sm font-semibold text-white shadow-xl">{{ message }}</p>
      <p v-if="errorMessage" class="rounded-2xl bg-red-600 px-4 py-3 text-center text-sm font-semibold text-white shadow-xl">{{ errorMessage }}</p>
    </div>
  </main>
</template>
