<script setup lang="ts">
import type { Item, Series } from '~/composables/useApi'

useHead({ title: 'Search' })
const route = useRoute()
const router = useRouter()
const q = ref(String(route.query.q || ''))
const res = ref<{ series: Series[]; films: Item[]; episodes: Item[] } | null>(null)
let timer: ReturnType<typeof setTimeout>

async function run() {
  if ((route.query.q || '') !== q.value) router.replace({ query: q.value ? { q: q.value } : {} })
  res.value = q.value.trim() ? await useApi().get(`/api/search?q=${encodeURIComponent(q.value)}`) : null
}
watch(q, () => { clearTimeout(timer); timer = setTimeout(run, 200) })
watch(() => route.query.q, v => { if (typeof v === 'string' && v !== q.value) q.value = v })
onMounted(() => { if (q.value) run() })
const empty = computed(() => res.value && !res.value.series.length && !res.value.films.length && !res.value.episodes.length)
</script>

<template>
  <div class="page">
    <input v-model="q" class="input big-search" type="search" placeholder="Search your library" aria-label="Search your library" autocomplete="off">
    <div v-if="!q.trim()" class="page-head"><div><h1>Search</h1><p>Type a title, a series or an episode name.</p></div></div>
    <div v-if="empty" class="empty"><h3>No matches</h3><p>Nothing in your library matches "{{ q }}".</p></div>
    <section v-if="res?.series.length" class="block">
      <div class="row-head"><h2>Series<span class="count">{{ res.series.length }}</span></h2></div>
      <div class="grid-wide"><MediaCard v-for="s in res.series" :key="s.id" :to="`/series/${s.id}`" :img="s.art?.backdrop || s.art?.poster" :title="s.title" :sub="`${s.seasons} ${s.seasons === 1 ? 'season' : 'seasons'}`" /></div>
    </section>
    <section v-if="res?.films.length" class="block">
      <div class="row-head"><h2>Films<span class="count">{{ res.films.length }}</span></h2></div>
      <div class="grid-wide"><MediaCard v-for="f in res.films" :key="f.id" :to="`/films/${f.id}`" :img="f.art?.backdrop || f.art?.thumb" :title="f.title" :sub="[f.year, duration(f.probe.duration)].filter(Boolean).join(', ')" :quality="quality(f)" /></div>
    </section>
    <section v-if="res?.episodes.length" class="block">
      <div class="row-head"><h2>Episodes<span class="count">{{ res.episodes.length }}</span></h2></div>
      <div class="grid-wide"><MediaCard v-for="e in res.episodes" :key="e.id" :to="`/watch/${e.id}`" :img="e.art?.thumb" :title="`${e.seriesTitle}: ${e.title}`" :sub="`S${e.season} E${e.episode}, ${duration(e.probe.duration)}`" :pct="percent(e)" /></div>
    </section>
  </div>
</template>

<style scoped>
.big-search { display: none; height: 50px; font-size: 16px; }
.block { display: flex; flex-direction: column; gap: 18px; }
@media (max-width: 760px) { .big-search { display: block; } }
</style>
