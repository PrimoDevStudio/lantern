<script setup lang="ts">
import type { Series } from '~/composables/useApi'

useHead({ title: 'Series' })
const sort = useState('seriesSort', () => 'title')
const list = ref<Series[] | null>(null)
async function load() { list.value = await useApi().get<Series[]>(`/api/series?sort=${sort.value}`) }
onMounted(load)
watch(sort, load)
</script>

<template>
  <div>
    <AppHeader />
    <main class="wrap page">
      <div class="row-head">
        <h1>Series</h1>
        <select v-model="sort" class="select" aria-label="Sort">
          <option value="title">A to Z</option>
          <option value="added">Recently added</option>
          <option value="year">Year</option>
        </select>
      </div>
      <div v-if="list" class="grid-poster">
        <PosterCard v-for="s in list" :key="s.id" :to="`/series/${s.id}`" :title="s.title" :poster="s.art?.poster"
          :badge="s.newEpisodes ? `${s.newEpisodes} new` : undefined"
          :sub="s.watched === s.episodes ? 'Watched' : `${s.seasons} ${s.seasons === 1 ? 'season' : 'seasons'}`" />
      </div>
      <p v-if="list && !list.length" class="empty">No series yet.</p>
    </main>
  </div>
</template>

<style scoped>
.page { padding-top: 12px; padding-bottom: 56px; display: flex; flex-direction: column; gap: 22px; }
h1 { font-size: 30px; font-weight: 800; }
</style>
