<script setup lang="ts">
import type { Item } from '~/composables/useApi'

useHead({ title: 'Films' })
const sort = useState('filmSort', () => 'title')
const list = ref<Item[] | null>(null)
async function load() { list.value = await useApi().get<Item[]>(`/api/films?sort=${sort.value}`) }
onMounted(load)
watch(sort, load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>Films</h1>
        <p v-if="list">{{ list.length }} {{ list.length === 1 ? 'film' : 'films' }} in your library</p>
      </div>
      <select v-model="sort" class="select" aria-label="Sort">
        <option value="title">A to Z</option>
        <option value="added">Recently added</option>
        <option value="year">Year</option>
      </select>
    </div>
    <div v-if="list && list.length" class="grid-wide">
      <MediaCard v-for="f in list" :key="f.id" :to="`/films/${f.id}`" :img="f.art?.backdrop || f.art?.thumb" :title="f.title"
        :sub="[f.year, f.progress?.completed && !f.progress.position ? 'Watched' : f.progress?.position ? left(f) : duration(f.probe.duration)].filter(Boolean).join(', ')"
        :quality="quality(f)" :pct="percent(f)" :done="f.progress?.completed && !f.progress.position" />
    </div>
    <div v-else-if="list" class="empty"><h3>No films yet</h3><p>Films show up here after the next scan.</p></div>
  </div>
</template>
