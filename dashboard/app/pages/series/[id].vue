<script setup lang="ts">
import type { Item, Series } from '~/composables/useApi'

const route = useRoute()
const api = useApi()
const data = ref<{ series: Series; episodes: Item[]; upNext: Item | null } | null>(null)
const season = ref<number>(1)

async function load() {
  data.value = await api.get(`/api/series/${route.params.id}`)
  useHead({ title: data.value!.series.title })
  const target = data.value!.upNext?.season ?? seasons.value[0]
  if (target !== undefined && !seasons.value.includes(season.value)) season.value = target
}
onMounted(async () => {
  await load()
  season.value = data.value!.upNext?.season ?? seasons.value[0] ?? 1
})

const seasons = computed(() => [...new Set((data.value?.episodes || []).map(e => e.season!))])
const episodes = computed(() => (data.value?.episodes || []).filter(e => e.season === season.value))

async function toggleWatched(e: Item) {
  const watched = !(e.progress?.completed && !e.progress.position)
  await api.post(`/api/items/${e.id}/watched`, { watched })
  await load()
}

function status(e: Item) {
  if (e.progress?.position) return left(e)
  if (e.progress?.completed) return 'Watched'
  return duration(e.probe.duration)
}
</script>

<template>
  <div v-if="data">
    <section class="hero">
      <img v-if="data.series.art?.backdrop" class="backdrop" :src="data.series.art.backdrop" alt="">
      <div class="shade" />
      <AppHeader overlay />
      <div class="wrap body">
        <h1>{{ data.series.title }}</h1>
        <p class="muted">
          {{ [data.series.year, `${data.series.seasons} ${data.series.seasons === 1 ? 'season' : 'seasons'}`, `${data.series.episodes} episodes`].filter(Boolean).join(', ') }}
        </p>
        <div class="actions">
          <NuxtLink v-if="data.upNext" :to="`/watch/${data.upNext.id}`" class="btn solid big">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4v16l13-8z" /></svg>
            {{ data.upNext.progress?.position ? 'Resume' : 'Play' }} {{ episodeCode(data.upNext) }}
          </NuxtLink>
          <NuxtLink v-else-if="data.episodes[0]" :to="`/watch/${data.episodes[0].id}`" class="btn solid big">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4v16l13-8z" /></svg>
            {{ data.series.watched ? 'Watch again from the start' : 'Play from the start' }}
          </NuxtLink>
        </div>
      </div>
    </section>

    <main class="wrap main">
      <div v-if="seasons.length > 1" class="seasons" role="tablist" aria-label="Seasons">
        <button v-for="s in seasons" :key="s" type="button" role="tab" :aria-selected="s === season" :class="{ on: s === season }" @click="season = s">
          Season {{ s }}
        </button>
      </div>
      <h2 v-else class="one">Season {{ season }}</h2>

      <ol class="episodes">
        <li v-for="e in episodes" :key="e.id" :class="{ current: data.upNext?.id === e.id }">
          <NuxtLink :to="`/watch/${e.id}`" class="ep">
            <Art :src="e.art?.thumb" :title="data.series.title" :label="''" class="thumb">
              <span v-if="percent(e)" class="progress" :style="{ width: `${percent(e)}%` }" />
              <span v-else-if="e.progress?.completed" class="progress done" />
            </Art>
            <div class="text">
              <span class="ep-title">{{ e.episode }}. {{ e.title }}</span>
              <span class="muted small">{{ status(e) }}<template v-if="quality(e)">, {{ quality(e) }}</template></span>
            </div>
          </NuxtLink>
          <button type="button" class="mark" :aria-label="e.progress?.completed && !e.progress.position ? `Mark ${e.title} as not watched` : `Mark ${e.title} as watched`" @click="toggleWatched(e)">
            <svg v-if="e.progress?.completed && !e.progress.position" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
            <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="8" /></svg>
          </button>
        </li>
      </ol>
    </main>
  </div>
</template>

<style scoped>
.hero { position: relative; min-height: 420px; background: #24343a; overflow: hidden; }
.backdrop { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.shade { position: absolute; inset: 0; background: linear-gradient(to bottom, rgba(18, 17, 16, 0.4), var(--bg)); }
.body { position: relative; padding-top: 170px; padding-bottom: 28px; display: flex; flex-direction: column; gap: 14px; }
h1 { font-size: clamp(34px, 5vw, 52px); font-weight: 800; letter-spacing: -0.03em; }
.actions { display: flex; gap: 12px; flex-wrap: wrap; margin-top: 4px; }
.big { height: 50px; padding: 0 24px; border-radius: 25px; font-size: 15px; }
.main { padding-bottom: 56px; display: flex; flex-direction: column; gap: 18px; }
.seasons { display: flex; gap: 8px; flex-wrap: wrap; }
.seasons button { height: 38px; padding: 0 16px; border-radius: 19px; border: 1px solid var(--line); background: transparent; color: var(--muted); font-weight: 600; }
.seasons button.on { background: var(--ink); color: var(--bg); border-color: var(--ink); }
.one { font-size: 17px; }
.episodes { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.episodes li { display: flex; align-items: center; gap: 12px; padding: 10px 12px; border-radius: 12px; }
.episodes li:hover, .episodes li.current { background: var(--raise); }
.ep { flex: 1; display: flex; align-items: center; gap: 16px; min-width: 0; }
.thumb { width: 176px; flex-shrink: 0; border-radius: 8px; }
.text { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.ep-title { font-weight: 700; }
.small { font-size: 13px; }
.progress { position: absolute; left: 0; bottom: 0; height: 3px; background: var(--accent); }
.progress.done { width: 100%; background: #6c665e; }
.mark { width: 40px; height: 40px; border-radius: 20px; border: 1px solid var(--line); background: transparent; color: var(--muted); display: flex; align-items: center; justify-content: center; flex-shrink: 0; }
.mark:hover { color: var(--ink); border-color: var(--muted); }
@media (max-width: 720px) {
  .thumb { width: 112px; }
  .episodes li { padding: 8px 4px; }
}
</style>
