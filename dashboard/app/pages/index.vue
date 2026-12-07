<script setup lang="ts">
import type { Item, Next, Series } from '~/composables/useApi'

useHead({ title: 'Lantern' })
const api = useApi()
type Home = { upNext: Next[]; recentSeries: Series[]; recentFilms: Item[]; counts: { series: number; films: number; episodes: number }; server: string; lastScan: string }
const data = ref<Home | null>(null)
const rails = ref<{ series: Series; episodes: Item[]; upNext: Item | null }[]>([])

onMounted(async () => {
  data.value = await api.get<Home>('/api/home')
  // The most recently added series each get a full row of episodes.
  const picks = data.value.recentSeries.slice(0, 4)
  rails.value = (await Promise.all(picks.map(s => api.get<{ series: Series; episodes: Item[]; upNext: Item | null }>(`/api/series/${s.id}`).catch(() => null))))
    .filter((r): r is NonNullable<typeof r> => !!r && r.episodes.length > 0)
})

const hero = computed(() => data.value?.upNext[0] || null)
const heroSeries = computed(() => (!hero.value ? data.value?.recentSeries[0] || null : null))
const heroFilm = computed(() => (!hero.value && !heroSeries.value ? data.value?.recentFilms[0] || null : null))
const continuing = computed(() => (data.value?.upNext || []).slice(1))

const heroImage = computed(() => hero.value?.item.art?.backdrop || hero.value?.item.art?.thumb || heroSeries.value?.art?.backdrop || heroFilm.value?.art?.backdrop || heroFilm.value?.art?.thumb || '')
const heroLabel = computed(() => {
  const n = hero.value
  if (n?.reason === 'continue') return 'Continue where you left off'
  if (n?.reason === 'new-season') return 'A new season is here'
  if (n) return 'Up next'
  return 'Recently added'
})
const heroKind = computed(() => {
  const it = hero.value?.item
  if (it?.kind === 'episode') return `Season ${it.season}, episode ${it.episode}`
  if (it || heroFilm.value) return 'Film'
  if (heroSeries.value) return `${heroSeries.value.seasons} ${heroSeries.value.seasons === 1 ? 'season' : 'seasons'}`
  return ''
})
const heroTitle = computed(() => (hero.value ? itemName(hero.value.item) : heroSeries.value?.title || heroFilm.value?.title || ''))
const heroFacts = computed(() => {
  const it = hero.value?.item || heroFilm.value
  if (it) return [it.kind === 'episode' ? it.title : it.year, it.progress?.position ? left(it) : duration(it.probe.duration), quality(it)].filter(Boolean).join('  ·  ')
  if (heroSeries.value) return `${heroSeries.value.episodes} episodes`
  return ''
})
const heroPlay = computed(() => {
  const it = hero.value?.item || heroFilm.value
  if (it) return { to: `/watch/${it.id}`, label: it.progress?.position ? 'Resume' : 'Play now' }
  if (heroSeries.value) return { to: `/series/${heroSeries.value.id}`, label: 'Open series' }
  return null
})
const heroMore = computed(() => {
  const it = hero.value?.item
  if (it?.seriesId) return { to: `/series/${it.seriesId}`, label: 'All episodes' }
  if (it) return { to: `/films/${it.id}`, label: 'Details' }
  if (heroFilm.value) return { to: `/films/${heroFilm.value.id}`, label: 'Details' }
  return null
})

function nextBadge(n: Next) {
  if (n.reason === 'new-season') return 'New season'
  if (n.reason === 'next') return 'Next episode'
  return undefined
}
function nextSub(it: Item) {
  const where = it.kind === 'episode' ? `S${it.season} E${it.episode}` : 'Film'
  return `${where}, ${it.progress?.position ? left(it) : duration(it.probe.duration)}`
}
const filmsShown = computed(() => data.value?.recentFilms.slice(0, 10) || [])
</script>

<template>
  <div v-if="data" class="page">
    <section v-if="heroTitle" class="feature">
      <img v-if="heroImage" :src="heroImage" alt="" class="feature-img">
      <div class="feature-shade" />
      <div class="feature-body">
        <span class="line">{{ heroLabel }}</span>
        <div class="feature-bottom">
          <div class="feature-text">
            <span class="kind">{{ heroKind }}</span>
            <h1>{{ heroTitle }}</h1>
            <p>{{ heroFacts }}</p>
            <div v-if="hero && percent(hero.item)" class="bar"><span :style="{ width: `${percent(hero.item)}%` }" /></div>
          </div>
          <div class="feature-actions">
            <NuxtLink v-if="heroMore" :to="heroMore.to" class="btn big">{{ heroMore.label }}</NuxtLink>
            <NuxtLink v-if="heroPlay" :to="heroPlay.to" class="btn solid big">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
              {{ heroPlay.label }}
            </NuxtLink>
          </div>
        </div>
      </div>
    </section>

    <section v-if="continuing.length" class="block">
      <div class="row-head"><h2>Keep watching<span class="count">{{ continuing.length }}</span></h2><NuxtLink to="/continue">See all</NuxtLink></div>
      <div class="grid-wide">
        <MediaCard v-for="n in continuing.slice(0, 8)" :key="n.item.id" :to="`/watch/${n.item.id}`" :img="n.item.art?.thumb" :title="itemName(n.item)"
          :sub="nextSub(n.item)" :quality="quality(n.item)" :pct="percent(n.item)" :badge="nextBadge(n)" />
      </div>
    </section>

    <SeriesRail v-for="r in rails" :key="r.series.id" :series="r.series" :episodes="r.episodes" :up-next="r.upNext" />

    <section v-if="data.recentSeries.length > rails.length" class="block">
      <div class="row-head"><h2>More series<span class="count">{{ data.counts.series }}</span></h2><NuxtLink to="/series">See all</NuxtLink></div>
      <div class="grid-wide">
        <MediaCard v-for="s in data.recentSeries.slice(rails.length)" :key="s.id" :to="`/series/${s.id}`" :img="s.art?.backdrop || s.art?.poster" :title="s.title"
          :badge="s.newEpisodes ? `${s.newEpisodes} new` : undefined" :sub="`${s.seasons} ${s.seasons === 1 ? 'season' : 'seasons'}, ${s.episodes} episodes`" />
      </div>
    </section>

    <section v-if="filmsShown.length" class="block">
      <div class="row-head"><h2>Films<span class="count">{{ data.counts.films }}</span></h2><NuxtLink to="/films">See all</NuxtLink></div>
      <div class="grid-wide">
        <MediaCard v-for="f in filmsShown" :key="f.id" :to="`/films/${f.id}`" :img="f.art?.backdrop || f.art?.thumb" :title="f.title"
          :sub="[f.year, f.progress?.position ? left(f) : duration(f.probe.duration)].filter(Boolean).join(', ')" :quality="quality(f)" :pct="percent(f)" />
      </div>
    </section>

    <div v-if="!data.recentSeries.length && !data.recentFilms.length" class="empty">
      <h3>Nothing in the library yet</h3>
      <p>Lantern looks in the folders set in LANTERN_LIBRARY. New files show up after the next scan.</p>
    </div>

    <footer class="foot">
      <span>{{ data.counts.series }} series, {{ data.counts.films }} films, {{ data.counts.episodes }} episodes</span>
      <span>Served from {{ data.server }}<template v-if="data.lastScan && !data.lastScan.startsWith('0001')">, last scan {{ ago(data.lastScan) }}</template></span>
    </footer>
  </div>
</template>

<style scoped>
.feature { position: relative; height: clamp(340px, 32vw, 470px); border-radius: 16px; overflow: hidden; background: #243024; }
.feature-img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; transition: transform 0.6s cubic-bezier(0.16, 1, 0.3, 1); }
.feature:hover .feature-img { transform: scale(1.02); }
.feature-shade { position: absolute; inset: 0; background: linear-gradient(90deg, rgba(9, 17, 11, 0.92), rgba(11, 20, 13, 0.6) 52%, rgba(11, 20, 13, 0.12)), linear-gradient(0deg, rgba(9, 16, 11, 0.7), transparent 60%); }
.feature-body { position: relative; height: 100%; padding: 28px clamp(24px, 4vw, 52px); display: flex; flex-direction: column; justify-content: space-between; }
.line { color: var(--accent); font-weight: 700; font-size: 13px; }
.feature-bottom { display: flex; align-items: end; justify-content: space-between; gap: 24px; }
.feature-text { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.kind { color: #d1dbc7; font-size: 13px; font-weight: 600; }
.feature h1 { font-size: clamp(38px, 5vw, 66px); line-height: 0.98; font-weight: 700; max-width: 760px; text-wrap: balance; }
.feature p { color: #d5ddd0; font-size: 14px; white-space: pre; }
.feature .bar { width: 260px; margin-top: 4px; }
.feature-actions { display: flex; gap: 10px; flex-shrink: 0; }
.block { display: flex; flex-direction: column; gap: 18px; }
.foot { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 12px; color: var(--faint); font-size: 12px; border-top: 1px solid var(--line); padding-top: 18px; }
@media (max-width: 760px) {
  .feature { height: 400px; }
  .feature-shade { background: linear-gradient(0deg, rgba(11, 19, 13, 0.94), transparent 85%), linear-gradient(90deg, rgba(12, 20, 11, 0.55), rgba(12, 20, 11, 0.25)); }
  .feature-bottom { flex-direction: column; align-items: start; gap: 18px; }
  .feature h1 { font-size: 40px; }
  .feature p { white-space: normal; }
}
</style>
