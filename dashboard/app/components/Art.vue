<script setup lang="ts">
// Artwork with a plain coloured fallback, so a library without posters still
// looks intentional.
const props = defineProps<{ src?: string; title: string; label?: string; ratio?: string }>()
const failed = ref(false)
watch(() => props.src, () => { failed.value = false })
</script>

<template>
  <div class="art" :style="{ aspectRatio: ratio || '16 / 9', background: tone(title) }">
    <img v-if="src && !failed" :src="src" alt="" loading="lazy" decoding="async" @error="failed = true">
    <span v-else class="fallback">{{ label ?? title }}</span>
    <slot />
  </div>
</template>

<style scoped>
.art { position: relative; overflow: hidden; border-radius: 12px; }
img { width: 100%; height: 100%; object-fit: cover; }
.fallback { position: absolute; left: 12px; right: 12px; bottom: 10px; font-weight: 800; font-size: 15px; line-height: 1.2; color: rgba(241, 237, 230, 0.9); }
</style>
