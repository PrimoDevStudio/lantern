<script setup lang="ts">
import type { Item, Series } from '~/composables/useApi'

useHead({ title: 'Search' })
const route = useRoute()
const router = useRouter()
const q = ref(String(route.query.q || ''))
const res = ref<{ series: Series[]; films: Item[]; episodes: Item[] } | null>(null)
let timer: ReturnType<typeof setTimeout>

async function run() {
  router.replace({ query: q.value ? { q: q.value } : {} })
  res.value = q.value.trim() ? await useApi().get(`/api/search?q=${encodeURIComponent(q.value)}`) : null
}
watch(q, () => { clearTimeout(timer); timer = setTimeout(run, 200) })
onMounted(() => { if (q.value) run(); document.getElementById('q')?.focus() })
const empty = computed(() => res.value && !res.value.series.length && !res.value.films.length && !res.value.episodes.length)
</script>

<template>
  <div>
    <AppHeader />
    <main class="wrap page">
      <input id="q" v-model="q" class="input search" type="search" placeholder="Search your library" aria-label="Search your library" autocomplete="off">
      <p v-if="empty" class="muted">Nothing in your library matches "{{ q }}".</p>
      <section v-if="res?.series.length" class="block">
        <h2>Series</h2>
        <div class="grid-poster"><PosterCard v-for="s in res.series" :key="s.id" :to="`/series/${s.id}`" :title="s.title" :poster="s.art?.poster" /></div>
      </section>
      <section v-if="res?.films.length" class="block">
        <h2>Films</h2>
        <div class="grid-poster"><PosterCard v-for="f in res.films" :key="f.id" :to="`/films/${f.id}`" :title="f.title" :poster="f.art?.poster || f.art?.thumb" /></div>
      </section>
      <section v-if="res?.episodes.length" class="block">
        <h2>Episodes</h2>
        <div class="grid-wide"><WideCard v-for="e in res.episodes" :key="e.id" :item="e" /></div>
      </section>
    </main>
  </div>
</template>

<style scoped>
.page { padding-top: 12px; padding-bottom: 56px; display: flex; flex-direction: column; gap: 28px; }
.search { height: 56px; font-size: 18px; border-radius: 14px; padding: 0 18px; }
.block { display: flex; flex-direction: column; gap: 14px; }
h2 { font-size: 19px; }
</style>
