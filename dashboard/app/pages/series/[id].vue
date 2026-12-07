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
const seasonList = computed(() => seasons.value.map(s => ({ season: s, episodes: (data.value?.episodes || []).filter(e => e.season === s).length })))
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
  <div v-if="data" class="page">
    <section class="feature">
      <img v-if="data.series.art?.backdrop" class="feature-img" :src="data.series.art.backdrop" alt="">
      <div class="feature-shade" />
      <div class="feature-body">
        <span class="kind">Series</span>
        <h1>{{ data.series.title }}</h1>
        <p class="facts">{{ [data.series.year, `${data.series.seasons} ${data.series.seasons === 1 ? 'season' : 'seasons'}`, `${data.series.episodes} episodes`].filter(Boolean).join('  ·  ') }}</p>
        <p v-if="data.series.overview" class="overview">{{ data.series.overview }}</p>
        <div class="actions">
          <NuxtLink v-if="data.upNext" :to="`/watch/${data.upNext.id}`" class="btn solid big">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
            {{ data.upNext.progress?.position ? 'Resume' : 'Play' }} {{ episodeCode(data.upNext) }}
          </NuxtLink>
          <NuxtLink v-else-if="data.episodes[0]" :to="`/watch/${data.episodes[0].id}`" class="btn solid big">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
            {{ data.series.watched ? 'Watch again from the start' : 'Play from the start' }}
          </NuxtLink>
        </div>
      </div>
    </section>

    <section class="episodes-block">
      <div class="row-head">
        <h2>Episodes<span class="count">{{ episodes.length }}</span></h2>
        <SeasonPicker v-if="seasons.length > 1" v-model="season" :seasons="seasonList" :label="data.series.title" />
        <span v-else class="muted">Season {{ season }}</span>
      </div>

      <ol class="episodes">
        <li v-for="e in episodes" :key="e.id" :class="{ current: data.upNext?.id === e.id }">
          <NuxtLink :to="`/watch/${e.id}`" class="ep">
            <Art :src="e.art?.thumb" :title="data.series.title" :label="''" class="thumb" ratio="16 / 10">
              <span class="overlay" aria-hidden="true"><svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor"><path d="M8 5v14l11-7z" /></svg></span>
              <span v-if="percent(e)" class="progress" :style="{ width: `${percent(e)}%` }" />
              <span v-else-if="e.progress?.completed" class="progress done" />
            </Art>
            <div class="text">
              <span class="code">S{{ e.season }} E{{ e.episode }}<template v-if="data.upNext?.id === e.id">, up next</template></span>
              <span class="ep-title">{{ e.title }}</span>
              <span class="muted small">{{ status(e) }}<template v-if="quality(e)">  ·  {{ quality(e) }}</template></span>
              <span v-if="e.overview" class="ep-overview">{{ e.overview }}</span>
            </div>
          </NuxtLink>
          <button type="button" class="mark" :aria-label="e.progress?.completed && !e.progress.position ? `Mark ${e.title} as not watched` : `Mark ${e.title} as watched`" @click="toggleWatched(e)">
            <svg v-if="e.progress?.completed && !e.progress.position" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
            <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="8" /></svg>
          </button>
        </li>
      </ol>
    </section>
  </div>
</template>

<style scoped>
.feature { position: relative; min-height: clamp(340px, 32vw, 460px); border-radius: 16px; overflow: hidden; background: #243024; display: flex; }
.feature-img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.feature-shade { position: absolute; inset: 0; background: linear-gradient(90deg, rgba(9, 17, 11, 0.94), rgba(11, 20, 13, 0.62) 55%, rgba(11, 20, 13, 0.15)), linear-gradient(0deg, rgba(9, 16, 11, 0.7), transparent 60%); }
.feature-body { position: relative; margin-top: auto; padding: 30px clamp(24px, 4vw, 52px); display: flex; flex-direction: column; gap: 12px; max-width: 760px; }
.kind { color: var(--accent); font-weight: 700; font-size: 13px; }
h1 { font-size: clamp(36px, 5vw, 62px); line-height: 1; font-weight: 700; text-wrap: balance; }
.facts { color: #d5ddd0; white-space: pre; }
.overview { color: var(--soft); line-height: 1.6; font-size: 14.5px; display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
.actions { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 6px; }
.episodes-block { display: flex; flex-direction: column; gap: 10px; }
.row-head { align-items: center; }
.episodes { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
.episodes li { display: flex; align-items: center; gap: 14px; padding: 12px; border-radius: 12px; }
.episodes li:hover { background: var(--raise); }
.episodes li.current { background: #1f281f; box-shadow: inset 3px 0 0 var(--accent); }
.ep { flex: 1; display: flex; align-items: center; gap: 18px; min-width: 0; }
.thumb { width: 210px; flex-shrink: 0; }
.thumb :deep(.art), .thumb { border-radius: 9px; }
.overlay { position: absolute; inset: 0; display: grid; place-items: center; background: rgba(7, 16, 11, 0.4); color: var(--accent); opacity: 0; transition: opacity 0.2s; }
.ep:hover .overlay { opacity: 1; }
.text { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.code { color: var(--accent); font-size: 12.5px; font-weight: 700; }
.ep-title { font-weight: 700; font-size: 15px; }
.small { font-size: 12.5px; white-space: pre; }
.ep-overview { color: var(--muted); font-size: 13px; line-height: 1.5; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; max-width: 80ch; }
.progress { position: absolute; left: 0; bottom: 0; height: 4px; background: var(--accent); }
.progress.done { width: 100%; background: #7d8a7a; }
.mark { width: 40px; height: 40px; border-radius: 10px; border: 1px solid var(--line-2); background: var(--raise); color: var(--muted); display: grid; place-items: center; flex-shrink: 0; }
.mark:hover { color: var(--accent); border-color: #7f9461; }
@media (max-width: 760px) {
  .thumb { width: 122px; }
  .ep { gap: 12px; }
  .episodes li { padding: 8px 4px; }
  .ep-overview { display: none; }
  .facts { white-space: normal; }
}
</style>
