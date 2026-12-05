<script setup lang="ts">
import type { Item } from '~/composables/useApi'

const route = useRoute()
const api = useApi()
const film = ref<Item | null>(null)
async function load() {
  film.value = await api.get<Item>(`/api/items/${route.params.id}`)
  useHead({ title: film.value.title })
}
onMounted(load)

const watched = computed(() => !!film.value?.progress?.completed && !film.value.progress.position)
async function toggleWatched() {
  await api.post(`/api/items/${film.value!.id}/watched`, { watched: !watched.value })
  await load()
}

const facts = computed(() => {
  const f = film.value
  if (!f) return ''
  const audio = f.probe.audio.length > 1 ? `${f.probe.audio.length} audio tracks` : ''
  return [f.year, duration(f.probe.duration), quality(f), f.probe.hdr ? 'HDR' : '', audio].filter(Boolean).join(', ')
})
</script>

<template>
  <div v-if="film">
    <section class="hero">
      <img v-if="film.art?.backdrop" class="backdrop" :src="film.art.backdrop" alt="">
      <div class="shade" />
      <AppHeader overlay />
      <div class="wrap body">
        <div v-if="film.art?.poster" class="poster"><img :src="film.art.poster" alt=""></div>
        <div class="info">
          <h1>{{ film.title }}</h1>
          <p class="muted">{{ facts }}</p>
          <p v-if="film.overview" class="overview">{{ film.overview }}</p>
          <div class="actions">
            <NuxtLink :to="`/watch/${film.id}`" class="btn solid big">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4v16l13-8z" /></svg>
              {{ film.progress?.position ? `Resume, ${left(film)}` : 'Play' }}
            </NuxtLink>
            <NuxtLink v-if="film.progress?.position" :to="`/watch/${film.id}?from=0`" class="btn big">Start over</NuxtLink>
            <button class="btn big" type="button" @click="toggleWatched">{{ watched ? 'Mark as not watched' : 'Mark as watched' }}</button>
          </div>
          <div v-if="percent(film)" class="bar"><span :style="{ width: `${percent(film)}%` }" /></div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.hero { position: relative; min-height: 100vh; background: #24343a; overflow: hidden; }
.backdrop { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.shade { position: absolute; inset: 0; background: linear-gradient(to right, rgba(18, 17, 16, 0.92) 0%, rgba(18, 17, 16, 0.6) 55%, rgba(18, 17, 16, 0.3) 100%); }
.body { position: relative; padding-top: 140px; padding-bottom: 48px; display: flex; gap: 36px; align-items: flex-end; flex-wrap: wrap; }
.poster { width: 220px; border-radius: 12px; overflow: hidden; box-shadow: 0 12px 40px rgba(0, 0, 0, 0.4); }
.poster img { width: 100%; }
.info { display: flex; flex-direction: column; gap: 14px; max-width: 640px; }
h1 { font-size: clamp(36px, 5vw, 56px); font-weight: 800; letter-spacing: -0.03em; line-height: 1.02; }
.overview { color: var(--soft); line-height: 1.6; font-size: 15px; }
.actions { display: flex; gap: 12px; flex-wrap: wrap; margin-top: 6px; }
.big { height: 50px; padding: 0 22px; border-radius: 25px; font-size: 15px; }
.bar { width: 280px; }
@media (max-width: 720px) {
  .poster { width: 140px; }
  .body { padding-top: 100px; gap: 22px; }
}
</style>
