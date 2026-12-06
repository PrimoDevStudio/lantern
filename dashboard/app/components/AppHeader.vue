<script setup lang="ts">
defineProps<{ overlay?: boolean }>()
const route = useRoute()
const { me, load } = useMe()
onMounted(() => { load().catch(() => {}) })

const links = [
  { to: '/', label: 'Home' },
  { to: '/series', label: 'Series' },
  { to: '/films', label: 'Films' },
]
function active(to: string) {
  return to === '/' ? route.path === '/' : route.path.startsWith(to)
}
</script>

<template>
  <header class="head" :class="{ overlay }">
    <div class="wrap topbar">
      <NuxtLink to="/" class="brand"><img src="/favicon.svg" alt="" width="28" height="28">Lantern</NuxtLink>
      <nav aria-label="Library">
        <NuxtLink v-for="l in links" :key="l.to" :to="l.to" :class="{ on: active(l.to) }" :aria-current="active(l.to) ? 'page' : undefined">{{ l.label }}</NuxtLink>
      </nav>
      <div class="right">
        <NuxtLink to="/search" class="round" aria-label="Search">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
        </NuxtLink>
        <NuxtLink v-if="me" to="/settings" class="avatar" :style="{ background: me.color }" :aria-label="`Settings for ${me.name}`">{{ me.name[0] }}</NuxtLink>
      </div>
    </div>
  </header>
</template>

<style scoped>
.head { position: relative; z-index: 10; }
.head.overlay { position: absolute; left: 0; right: 0; top: 0; }
.topbar { height: 72px; display: flex; align-items: center; gap: 30px; }
.brand { font-weight: 800; font-size: 20px; letter-spacing: -0.02em; display: inline-flex; align-items: center; gap: 10px; }
nav { display: flex; gap: 24px; font-weight: 600; }
nav a { color: #c9c3b8; }
nav a:hover, nav a.on { color: var(--ink); }
.right { margin-left: auto; display: flex; gap: 12px; align-items: center; }
.round { width: 40px; height: 40px; border-radius: 20px; background: rgba(18, 17, 16, 0.45); display: flex; align-items: center; justify-content: center; }
.avatar { width: 40px; height: 40px; border-radius: 20px; border: 2px solid var(--ink); color: #fff; font-weight: 700; display: flex; align-items: center; justify-content: center; }
@media (max-width: 720px) {
  .topbar { gap: 16px; height: 60px; }
  nav { gap: 16px; }
  .brand { font-size: 18px; }
}
@media (max-width: 420px) {
  .brand { display: none; }
}
</style>
