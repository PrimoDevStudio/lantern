<script setup lang="ts">
import type { Item, Series } from '~/composables/useApi'

// One series as a single swipeable row of episodes, with a season menu.
const props = defineProps<{ series: Series; episodes: Item[]; upNext?: Item | null }>()
const seasons = computed(() => {
  const m = new Map<number, number>()
  for (const e of props.episodes) m.set(e.season!, (m.get(e.season!) || 0) + 1)
  return [...m.entries()].sort((a, b) => a[0] - b[0]).map(([season, episodes]) => ({ season, episodes }))
})
const season = ref(props.upNext?.season ?? seasons.value[0]?.season ?? 1)
const shown = computed(() => props.episodes.filter(e => e.season === season.value))
const rail = ref<HTMLElement | null>(null)
const canBack = ref(false)
const canNext = ref(false)

function update() {
  const r = rail.value
  if (!r) return
  canBack.value = r.scrollLeft > 2
  canNext.value = r.scrollLeft + r.clientWidth < r.scrollWidth - 2
}
function scroll(dir: number) {
  const r = rail.value
  if (!r) return
  r.scrollBy({ left: dir * Math.max(r.clientWidth * 0.85, 220), behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
}
watch(season, async () => {
  await nextTick()
  if (rail.value) rail.value.scrollLeft = 0
  update()
})
onMounted(async () => {
  await nextTick()
  // Start the row at the episode to watch next.
  const i = shown.value.findIndex(e => e.id === props.upNext?.id)
  if (i > 0 && rail.value) {
    const card = rail.value.children[i] as HTMLElement | undefined
    if (card) rail.value.scrollLeft = card.offsetLeft - rail.value.offsetLeft
  }
  update()
  window.addEventListener('resize', update)
})
onBeforeUnmount(() => window.removeEventListener('resize', update))

function sub(e: Item) {
  const code = `S${e.season} E${e.episode}`
  if (e.progress?.position) return `${code}, ${left(e)}`
  if (e.progress?.completed) return `${code}, watched`
  return `${code}, ${duration(e.probe.duration)}`
}
</script>

<template>
  <section class="series">
    <div class="head">
      <div class="title">
        <h2><NuxtLink :to="`/series/${series.id}`">{{ series.title }}</NuxtLink></h2>
        <span>{{ shown.length }} {{ shown.length === 1 ? 'episode' : 'episodes' }}</span>
      </div>
      <div class="tools">
        <SeasonPicker v-if="seasons.length > 1" v-model="season" :seasons="seasons" :label="series.title" />
        <span v-else class="one">Season {{ season }}</span>
        <div class="arrows">
          <button type="button" :disabled="!canBack" :aria-label="`Scroll ${series.title} episodes left`" @click="scroll(-1)"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M19 12H5M11 6l-6 6 6 6" /></svg></button>
          <button type="button" :disabled="!canNext" :aria-label="`Scroll ${series.title} episodes right`" @click="scroll(1)"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6" /></svg></button>
        </div>
      </div>
    </div>
    <p v-if="series.overview" class="overview">{{ series.overview }}</p>
    <div ref="rail" class="rail" role="region" :aria-label="`${series.title}, season ${season}`" tabindex="0" @scroll.passive="update">
      <MediaCard v-for="e in shown" :key="e.id" class="ep" :to="`/watch/${e.id}`" :img="e.art?.thumb" :title="e.title" :sub="sub(e)"
        :quality="quality(e)" :pct="percent(e)" :done="e.progress?.completed && !e.progress.position" :badge="upNext?.id === e.id ? (e.progress?.position ? 'Continue' : 'Up next') : undefined" />
    </div>
  </section>
</template>

<style scoped>
.series { display: flex; flex-direction: column; gap: 16px; }
.head { display: flex; justify-content: space-between; align-items: end; gap: 12px; border-bottom: 1px solid var(--line); padding-bottom: 12px; }
.title { display: flex; align-items: baseline; gap: 12px; min-width: 0; }
.title h2 { font-size: 19px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.title h2 a:hover { color: var(--accent); }
.title span { color: var(--muted); font-size: 12.5px; white-space: nowrap; }
.tools { display: flex; align-items: center; gap: 10px; }
.one { font-size: 12.5px; font-weight: 700; color: var(--muted); }
.arrows { display: flex; gap: 6px; }
.arrows button { width: 38px; height: 38px; border-radius: 9px; border: 1px solid #3d4a3f; background: #1f2720; display: grid; place-items: center; }
.arrows button:hover:not(:disabled) { color: var(--accent); border-color: #849663; }
.overview { max-width: 88ch; margin-top: -4px; color: var(--muted); font-size: 13px; line-height: 1.55; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.rail { display: flex; gap: 17px; overflow-x: auto; overflow-y: hidden; scroll-snap-type: x mandatory; overscroll-behavior-x: contain; padding: 2px 2px 14px; scrollbar-width: thin; scrollbar-color: #4f5f4a transparent; }
.ep { flex: 0 0 clamp(210px, 20vw, 270px); scroll-snap-align: start; }
@media (max-width: 760px) {
  .head { flex-wrap: wrap; align-items: center; }
  .title { flex: 1 1 100%; }
  .tools { width: 100%; justify-content: space-between; }
  .ep { flex-basis: min(68vw, 260px); }
  .rail { gap: 12px; }
}
</style>
