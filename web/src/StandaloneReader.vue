<template>
  <div class="standalone-root">
    <div v-if="loading" class="standalone-state">
      <span class="standalone-spinner" />
      <span>Opening book…</span>
    </div>
    <div v-else-if="error" class="standalone-state">
      <strong>Could not open this book</strong>
      <span>{{ error }}</span>
      <button @click="closeWindow">Close tab</button>
    </div>
    <Reader
      v-else-if="api && file && handoff"
      :api="api"
      :book-key="handoff.bookKey"
      :file="file"
      :filename="handoff.filename"
      :title="handoff.title"
      :author="handoff.author"
      @close="closeWindow"
    />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import Reader from './Reader.vue'
import type { ReaderApi } from './apiCore'
import { takeHandoff, type HandoffRecord } from './handoff'
import { createStandaloneApi } from './standaloneApi'

const loading = ref(true)
const error = ref('')
const loadingTicket = new URLSearchParams(window.location.search).get('ticket') || ''
const api = ref<ReaderApi | null>(null)
const handoff = ref<HandoffRecord | null>(null)
const file = ref<File | null>(null)

function closeWindow() {
  window.close()
  window.setTimeout(() => {
    if (!window.closed) error.value = 'This reader tab can be closed manually.'
  }, 250)
}

onMounted(async () => {
  try {
    if (!loadingTicket) throw new Error('Missing reader ticket')
    const record = await takeHandoff(loadingTicket)
    if (!record) throw new Error('This book session has expired or was already opened')
    handoff.value = record
    file.value = new File([record.bytes], record.filename || 'book.epub', { type: 'application/epub+zip' })
    api.value = createStandaloneApi(loadingTicket)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
})
</script>

<style>
html, body, #app { width: 100%; height: 100%; margin: 0; overflow: hidden; background: var(--cal-bg); }
.standalone-root { position: fixed; inset: 0; background: var(--cal-bg); color: var(--cal-ink); font-family: var(--cal-font-sans); }
.standalone-state { height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; color: var(--cal-ink-2); font-size: 14px; padding: 24px; text-align: center; }
.standalone-state strong { color: var(--cal-ink); font-size: 16px; }
.standalone-state button { border: 1px solid var(--cal-line); background: var(--cal-panel); color: var(--cal-ink); border-radius: 8px; padding: 7px 14px; cursor: pointer; font: inherit; }
.standalone-spinner { width: 24px; height: 24px; border-radius: 50%; border: 2px solid var(--cal-line); border-top-color: var(--cal-accent); animation: standalone-spin 0.9s linear infinite; }
@keyframes standalone-spin { to { transform: rotate(360deg); } }
</style>
