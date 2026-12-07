<script setup lang="ts">
import type { Next } from '~/composables/useApi'

useHead({ title: 'Continue watching' })
const list = ref<Next[] | null>(null)
onMounted(async () => {
  list.value = (await useApi().get<{ upNext: Next[] }>('/api/home')).upNext
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>Continue watching</h1>
        <p>Where you left off, and the next episode of what you are watching.</p>
      </div>
    </div>
    <div v-if="list && list.length" class="grid-wide">
      <MediaCard v-for="n in list" :key="n.item.id" :to="`/watch/${n.item.id}`" :img="n.item.art?.thumb" :title="itemName(n.item)"
        :sub="`${n.item.kind === 'episode' ? `S${n.item.season} E${n.item.episode}` : 'Film'}, ${n.item.progress?.position ? left(n.item) : duration(n.item.probe.duration)}`"
        :quality="quality(n.item)" :pct="percent(n.item)" :badge="n.reason === 'new-season' ? 'New season' : n.reason === 'next' ? 'Next episode' : undefined" />
    </div>
    <div v-else-if="list" class="empty">
      <h3>Nothing in progress</h3>
      <p>Start a film or an episode and it shows up here.</p>
    </div>
  </div>
</template>
