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
const copied = ref(false)
async function copyLink() {
  await navigator.clipboard.writeText(`${location.origin}/stream/${film.value!.id}`)
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}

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
  <div v-if="film" class="page">
    <section class="feature">
      <img v-if="film.art?.backdrop || film.art?.thumb" class="feature-img" :src="film.art?.backdrop || film.art?.thumb" alt="">
      <div class="feature-shade" />
      <div class="feature-body">
        <div v-if="film.art?.poster && film.art.poster !== film.art.thumb" class="poster"><img :src="film.art.poster" alt=""></div>
        <div class="info">
          <span class="kind">Film</span>
          <h1>{{ film.title }}</h1>
          <p class="facts">{{ facts }}</p>
          <p v-if="film.overview" class="overview">{{ film.overview }}</p>
          <div v-if="percent(film)" class="bar"><span :style="{ width: `${percent(film)}%` }" /></div>
          <div class="actions">
            <NuxtLink :to="`/watch/${film.id}`" class="btn solid big">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
              {{ film.progress?.position ? `Resume, ${left(film)}` : 'Play now' }}
            </NuxtLink>
            <NuxtLink v-if="film.progress?.position" :to="`/watch/${film.id}?from=0`" class="btn big">Start over</NuxtLink>
            <button class="btn big" type="button" @click="toggleWatched">{{ watched ? 'Mark as not watched' : 'Mark as watched' }}</button>
          </div>
        </div>
      </div>
    </section>

    <section class="file">
      <div>
        <strong>The original file</strong>
        <span>{{ film.probe.container.toUpperCase() }}, {{ film.probe.videoCodec.toUpperCase() }}, {{ quality(film) }}. Open it in VLC, mpv or any player that takes a link.</span>
      </div>
      <div class="file-actions">
        <button type="button" class="btn small" @click="copyLink">{{ copied ? 'Copied' : 'Copy direct link' }}</button>
        <a :href="`/stream/${film.id}`" class="btn small" target="_blank" rel="noopener">Open original</a>
      </div>
    </section>
  </div>
</template>

<style scoped>
.feature { position: relative; min-height: clamp(380px, 38vw, 540px); border-radius: 16px; overflow: hidden; background: #243024; display: flex; }
.feature-img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.feature-shade { position: absolute; inset: 0; background: linear-gradient(90deg, rgba(9, 17, 11, 0.94), rgba(11, 20, 13, 0.7) 55%, rgba(11, 20, 13, 0.2)), linear-gradient(0deg, rgba(9, 16, 11, 0.7), transparent 60%); }
.feature-body { position: relative; margin-top: auto; padding: 32px clamp(24px, 4vw, 52px); display: flex; gap: 32px; align-items: flex-end; width: 100%; }
.poster { width: 190px; flex-shrink: 0; border-radius: 12px; overflow: hidden; box-shadow: 0 16px 40px rgba(0, 0, 0, 0.45); }
.poster img { width: 100%; }
.info { display: flex; flex-direction: column; gap: 12px; max-width: 680px; }
.kind { color: var(--accent); font-weight: 700; font-size: 13px; }
h1 { font-size: clamp(36px, 5vw, 60px); line-height: 1; font-weight: 700; text-wrap: balance; }
.facts { color: #d5ddd0; }
.overview { color: var(--soft); line-height: 1.6; font-size: 14.5px; }
.bar { width: 280px; }
.actions { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 6px; }
.file { display: flex; justify-content: space-between; align-items: center; gap: 18px; flex-wrap: wrap; padding: 18px 20px; border-radius: 14px; border: 1px solid var(--line); background: var(--raise); }
.file strong { display: block; font-size: 14px; }
.file span { display: block; color: var(--muted); font-size: 13px; margin-top: 4px; }
.file-actions { display: flex; gap: 8px; }
@media (max-width: 760px) {
  .poster { display: none; }
  .feature-body { padding: 22px; }
}
</style>
