<script setup lang="ts">
import type { Item, Next, Series } from '~/composables/useApi'

useHead({ title: 'Lantern' })
const api = useApi()
const data = ref<{ upNext: Next[]; recentSeries: Series[]; recentFilms: Item[]; counts: { series: number; films: number; episodes: number }; server: string; lastScan: string } | null>(null)

onMounted(async () => {
  data.value = await api.get('/api/home')
})

const hero = computed(() => data.value?.upNext[0] || null)
const rest = computed(() => data.value?.upNext.slice(hero.value ? 1 : 0) || [])
const heroSeries = computed(() => (!hero.value ? data.value?.recentSeries[0] : null))

function badge(n: Next) {
  if (n.reason === 'new-season') return 'New season'
  if (n.reason === 'next') return 'Next episode'
  return undefined
}

const heroText = computed(() => {
  const n = hero.value
  if (!n) return ''
  const it = n.item
  if (it.kind === 'episode') return `Season ${it.season}, episode ${it.episode}. ${it.title}.`
  return [it.year, quality(it), duration(it.probe.duration)].filter(Boolean).join(', ')
})

const heroLabel = computed(() => {
  const n = hero.value
  if (!n) return ''
  if (n.reason === 'continue') return 'Continue where you left off'
  if (n.reason === 'new-season') return 'New season'
  return 'Up next'
})
</script>

<template>
  <div>
    <section class="hero" :class="{ short: !hero && !heroSeries }">
      <img v-if="hero?.item.art?.backdrop || heroSeries?.art?.backdrop" class="backdrop" :src="hero?.item.art?.backdrop || heroSeries?.art?.backdrop" alt="">
      <div class="shade" />
      <AppHeader overlay />
      <div v-if="hero" class="wrap hero-body">
        <span class="label">{{ heroLabel }}</span>
        <h1>{{ itemName(hero.item) }}</h1>
        <p class="lead">{{ heroText }}</p>
        <div class="actions">
          <NuxtLink :to="`/watch/${hero.item.id}`" class="btn solid big">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4v16l13-8z" /></svg>
            {{ hero.item.progress?.position ? `Resume, ${left(hero.item)}` : 'Play' }}
          </NuxtLink>
          <NuxtLink v-if="hero.item.seriesId" :to="`/series/${hero.item.seriesId}`" class="btn big">All episodes</NuxtLink>
          <NuxtLink v-else :to="`/films/${hero.item.id}`" class="btn big">Details</NuxtLink>
        </div>
        <div v-if="percent(hero.item)" class="bar hero-bar"><span :style="{ width: `${percent(hero.item)}%` }" /></div>
      </div>
      <div v-else-if="heroSeries" class="wrap hero-body">
        <span class="label">Recently added</span>
        <h1>{{ heroSeries.title }}</h1>
        <p class="lead">{{ heroSeries.seasons }} {{ heroSeries.seasons === 1 ? 'season' : 'seasons' }}, {{ heroSeries.episodes }} episodes</p>
        <div class="actions"><NuxtLink :to="`/series/${heroSeries.id}`" class="btn solid big">Open</NuxtLink></div>
      </div>
    </section>

    <main v-if="data" class="wrap main">
      <section v-if="rest.length" class="row">
        <div class="row-head"><h2>Up next</h2></div>
        <div class="grid-wide">
          <WideCard v-for="(n, i) in rest" :key="n.item.id" :item="n.item" :badge="badge(n)" :highlight="i === 0 && n.reason === 'continue'" />
        </div>
      </section>

      <section v-if="data.recentSeries.length" class="row">
        <div class="row-head"><h2>Series</h2><NuxtLink to="/series">See all</NuxtLink></div>
        <div class="grid-poster">
          <PosterCard v-for="s in data.recentSeries" :key="s.id" :to="`/series/${s.id}`" :title="s.title" :poster="s.art?.poster"
            :badge="s.newEpisodes ? `${s.newEpisodes} new` : undefined" />
        </div>
      </section>

      <section v-if="data.recentFilms.length" class="row">
        <div class="row-head"><h2>Films</h2><NuxtLink to="/films">See all</NuxtLink></div>
        <div class="grid-poster">
          <PosterCard v-for="f in data.recentFilms" :key="f.id" :to="`/films/${f.id}`" :title="f.title" :poster="f.art?.poster || f.art?.thumb" />
        </div>
      </section>

      <div v-if="!data.recentSeries.length && !data.recentFilms.length" class="empty">
        <p>Nothing in the library yet.</p>
        <p class="faint">Lantern is looking in the folders set in LANTERN_LIBRARY. New files show up after the next scan.</p>
      </div>

      <footer class="foot">
        <span>Your library only. {{ data.counts.series }} series, {{ data.counts.films }} films.</span>
        <span>Server: {{ data.server }}<template v-if="data.lastScan && !data.lastScan.startsWith('0001')">, last scan {{ ago(data.lastScan) }}</template></span>
      </footer>
    </main>
  </div>
</template>

<style scoped>
.hero { position: relative; min-height: 560px; background: #24343a; overflow: hidden; display: flex; flex-direction: column; }
.hero.short { min-height: 140px; background: var(--bg); }
.backdrop { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.shade { position: absolute; inset: 0; background: linear-gradient(to bottom, rgba(18, 17, 16, 0.35) 0%, rgba(18, 17, 16, 0.25) 45%, var(--bg) 100%); }
.hero-body { position: relative; padding-top: 150px; padding-bottom: 40px; display: flex; flex-direction: column; gap: 18px; width: 100%; }
.label { font-weight: 600; color: var(--warm); }
h1 { font-size: clamp(40px, 6vw, 60px); line-height: 1; letter-spacing: -0.035em; font-weight: 800; max-width: 720px; }
.lead { max-width: 560px; font-size: 16px; line-height: 1.6; color: var(--soft); }
.actions { display: flex; gap: 12px; flex-wrap: wrap; }
.big { height: 50px; padding: 0 24px; border-radius: 25px; font-size: 15px; }
.hero-bar { width: 280px; }
.main { padding-top: 8px; padding-bottom: 56px; display: flex; flex-direction: column; gap: 40px; }
.row { display: flex; flex-direction: column; gap: 14px; }
.foot { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 12px; color: #9a948a; font-size: 12.5px; border-top: 1px solid #26241f; padding-top: 18px; }
@media (max-width: 720px) {
  .hero { min-height: 480px; }
  .hero-body { padding-top: 120px; }
}
</style>
