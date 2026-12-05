<script setup lang="ts">
defineProps<{ to: string; title: string; poster?: string; badge?: string; sub?: string }>()
</script>

<template>
  <NuxtLink :to="to" class="poster">
    <Art :src="poster" :title="title" ratio="2 / 3">
      <span v-if="badge" class="badge dark corner">{{ badge }}</span>
    </Art>
    <span class="name">{{ title }}</span>
    <span v-if="sub" class="sub">{{ sub }}</span>
  </NuxtLink>
</template>

<style scoped>
.poster { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.poster :deep(.art) { border-radius: 10px; }
.corner { position: absolute; left: 8px; bottom: 8px; }
.name { font-weight: 700; font-size: 13.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-bottom: -4px; }
.sub { color: var(--muted); font-size: 12.5px; }
.poster:hover :deep(img) { transform: scale(1.03); }
:deep(img) { transition: transform 0.25s; }
</style>
