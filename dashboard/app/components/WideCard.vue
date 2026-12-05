<script setup lang="ts">
import type { Item } from '~/composables/useApi'

const props = defineProps<{ item: Item; badge?: string; highlight?: boolean }>()
const pct = computed(() => percent(props.item))
const sub = computed(() => {
  const it = props.item
  if (it.kind === 'film') return it.progress?.position ? `Film, ${left(it)}` : `Film, ${duration(it.probe.duration)}`
  const code = `${episodeCode(it)}, ${it.title}`
  return it.progress?.position ? `${episodeCode(it)}, ${left(it)}` : code
})
</script>

<template>
  <NuxtLink :to="`/watch/${item.id}`" class="card" :aria-label="`Play ${itemName(item)}, ${sub}`">
    <Art :src="item.art?.thumb" :title="itemName(item)" :class="{ ring: highlight }">
      <span class="play" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><path d="M7 4v16l13-8z" /></svg></span>
      <span v-if="badge" class="badge corner">{{ badge }}</span>
      <span v-if="pct" class="progress" :style="{ width: `${pct}%` }" />
    </Art>
    <div>
      <div class="name">{{ itemName(item) }}</div>
      <div class="sub">{{ sub }}</div>
    </div>
  </NuxtLink>
</template>

<style scoped>
.card { display: flex; flex-direction: column; gap: 10px; }
.ring { box-shadow: 0 0 0 3px var(--accent); }
.play { position: absolute; left: 14px; top: 14px; width: 42px; height: 42px; border-radius: 21px; background: rgba(18, 17, 16, 0.6); display: flex; align-items: center; justify-content: center; opacity: 0; transition: opacity 0.15s; }
.card:hover .play, .card:focus-visible .play, .ring .play { opacity: 1; }
.corner { position: absolute; right: 10px; top: 10px; }
.progress { position: absolute; left: 0; bottom: 0; height: 4px; background: var(--accent); }
.name { font-weight: 700; }
.sub { color: var(--muted); font-size: 13px; margin-top: 2px; }
.card:hover :deep(img) { transform: scale(1.02); }
:deep(img) { transition: transform 0.25s; }
</style>
