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
  <div>
    <AppHeader />
    <main class="wrap page">
      <div class="row-head">
        <h1>Films</h1>
        <select v-model="sort" class="select" aria-label="Sort">
          <option value="title">A to Z</option>
          <option value="added">Recently added</option>
          <option value="year">Year</option>
        </select>
      </div>
      <div v-if="list" class="grid-poster">
        <PosterCard v-for="f in list" :key="f.id" :to="`/films/${f.id}`" :title="f.title" :poster="f.art?.poster || f.art?.thumb"
          :sub="f.progress?.completed && !f.progress.position ? 'Watched' : f.year ? String(f.year) : undefined" />
      </div>
      <p v-if="list && !list.length" class="empty">No films yet.</p>
    </main>
  </div>
</template>

<style scoped>
.page { padding-top: 12px; padding-bottom: 56px; display: flex; flex-direction: column; gap: 22px; }
h1 { font-size: 30px; font-weight: 800; }
</style>
