<script setup lang="ts">
import type { Series } from '~/composables/useApi'

useHead({ title: 'Series' })
const sort = useState('seriesSort', () => 'title')
const list = ref<Series[] | null>(null)
async function load() { list.value = await useApi().get<Series[]>(`/api/series?sort=${sort.value}`) }
onMounted(load)
watch(sort, load)

function sub(s: Series) {
  const seasons = `${s.seasons} ${s.seasons === 1 ? 'season' : 'seasons'}`
  if (s.watched === s.episodes) return `${seasons}, watched`
  if (s.watched) return `${seasons}, ${s.episodes - s.watched} to watch`
  return `${seasons}, ${s.episodes} episodes`
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>Series</h1>
        <p v-if="list">{{ list.length }} {{ list.length === 1 ? 'series' : 'series' }} in your library</p>
      </div>
      <select v-model="sort" class="select" aria-label="Sort">
        <option value="title">A to Z</option>
        <option value="added">Recently added</option>
        <option value="year">Year</option>
      </select>
    </div>
    <div v-if="list && list.length" class="grid-wide">
      <MediaCard v-for="s in list" :key="s.id" :to="`/series/${s.id}`" :img="s.art?.backdrop || s.art?.poster" :title="s.title" :sub="sub(s)"
        :badge="s.newEpisodes ? `${s.newEpisodes} new` : undefined" :done="s.watched === s.episodes" />
    </div>
    <div v-else-if="list" class="empty"><h3>No series yet</h3><p>Folders with episodes named like S01E02 show up here after the next scan.</p></div>
  </div>
</template>
