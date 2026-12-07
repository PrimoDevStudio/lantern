<script setup lang="ts">
// A 16:10 still with a play overlay, used for episodes, films and anything in progress.
defineProps<{ to: string; img?: string; title: string; sub?: string; quality?: string; pct?: number; badge?: string; done?: boolean }>()
</script>

<template>
  <NuxtLink :to="to" class="card">
    <Art :src="img" :title="title" ratio="16 / 10">
      <span class="overlay" aria-hidden="true"><span class="play"><svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor"><path d="M8 5v14l11-7z" /></svg></span></span>
      <span v-if="badge" class="badge accent tl">{{ badge }}</span>
      <span v-if="quality" class="badge tr">{{ quality }}</span>
      <span v-if="pct" class="progress"><span :style="{ width: `${pct}%` }" /></span>
      <span v-else-if="done" class="progress"><span class="done" style="width: 100%" /></span>
    </Art>
    <span class="details">
      <span class="text">
        <strong>{{ title }}</strong>
        <small v-if="sub">{{ sub }}</small>
      </span>
      <svg class="arrow" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6" /></svg>
    </span>
  </NuxtLink>
</template>

<style scoped>
.card { display: flex; flex-direction: column; min-width: 0; }
.card :deep(.art) { border-radius: 11px; background: linear-gradient(145deg, #273527, #161c18) !important; }
.card :deep(img) { transition: transform 0.45s cubic-bezier(0.16, 1, 0.3, 1); }
.card:hover :deep(img), .card:focus-visible :deep(img) { transform: scale(1.05); }
.overlay { position: absolute; inset: 0; display: grid; place-items: center; background: rgba(7, 16, 11, 0.38); opacity: 0; transition: opacity 0.2s; }
.card:hover .overlay, .card:focus-visible .overlay { opacity: 1; }
.play { width: 46px; height: 46px; border-radius: 50%; background: var(--accent); color: var(--accent-ink); display: grid; place-items: center; padding-left: 2px; }
.tl { position: absolute; left: 10px; top: 10px; }
.tr { position: absolute; right: 10px; top: 10px; }
.progress { position: absolute; left: 0; right: 0; bottom: 0; height: 4px; background: rgba(255, 255, 255, 0.25); }
.progress > span { display: block; height: 100%; background: var(--accent); }
.progress > span.done { background: #7d8a7a; }
.details { display: flex; justify-content: space-between; gap: 8px; margin: 12px 2px 0; }
.text { display: grid; gap: 4px; min-width: 0; }
.text strong { font-size: 13.5px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.text small { font-size: 12px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.arrow { flex-shrink: 0; color: var(--faint); transition: transform 0.2s, color 0.2s; margin-top: 1px; }
.card:hover .arrow { transform: translateX(3px); color: var(--accent); }
@media (max-width: 760px) { .arrow { display: none; } }
</style>
