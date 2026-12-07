<script setup lang="ts">
// A compact season menu, so a long series stays one row instead of a stack of rows.
const props = defineProps<{ seasons: { season: number; episodes: number }[]; label: string }>()
const model = defineModel<number>({ required: true })
const open = ref(false)
const root = ref<HTMLElement | null>(null)

function choose(s: number) {
  model.value = s
  open.value = false
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') { open.value = false; return }
  if (!['ArrowDown', 'ArrowUp'].includes(e.key)) return
  e.preventDefault()
  const opts = [...(root.value?.querySelectorAll<HTMLButtonElement>('[role="option"]') || [])]
  const i = opts.indexOf(document.activeElement as HTMLButtonElement)
  opts[(i + (e.key === 'ArrowDown' ? 1 : -1) + opts.length) % opts.length]?.focus()
}
function outside(e: MouseEvent) { if (open.value && !root.value?.contains(e.target as Node)) open.value = false }
onMounted(() => document.addEventListener('click', outside))
onBeforeUnmount(() => document.removeEventListener('click', outside))
watch(open, async o => {
  if (!o) return
  await nextTick()
  root.value?.querySelector<HTMLButtonElement>('[aria-selected="true"]')?.focus()
})
</script>

<template>
  <div ref="root" class="picker" @keydown="onKey">
    <button type="button" class="trigger" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open">
      <span>Season {{ model }}</span>
      <svg :class="{ up: open }" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    <div v-if="open" class="menu" role="listbox" :aria-label="`${label} seasons`">
      <button v-for="s in props.seasons" :key="s.season" type="button" role="option" :aria-selected="s.season === model" @click="choose(s.season)">
        <span>Season {{ s.season }}<small>{{ s.episodes }} {{ s.episodes === 1 ? 'episode' : 'episodes' }}</small></span>
        <svg v-if="s.season === model" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
      </button>
    </div>
  </div>
</template>

<style scoped>
.picker { position: relative; z-index: 4; }
.trigger { height: 38px; min-width: 140px; display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 0 12px; border-radius: 9px; border: 1px solid #455448; background: #1f2921; font-size: 12.5px; font-weight: 700; }
.trigger:hover, .trigger[aria-expanded='true'] { border-color: #85985e; background: #273327; }
.trigger svg { color: var(--accent); transition: transform 0.2s; }
.trigger svg.up { transform: rotate(180deg); }
.menu { position: absolute; top: calc(100% + 6px); left: 0; width: 210px; max-height: 290px; overflow-y: auto; padding: 5px; border-radius: 10px; border: 1px solid #52614f; background: #212a23; box-shadow: 0 14px 35px rgba(3, 8, 3, 0.7); }
.menu button { width: 100%; display: flex; justify-content: space-between; align-items: center; gap: 10px; padding: 10px 11px; border: 0; border-radius: 7px; background: transparent; text-align: left; font-size: 12.5px; font-weight: 700; }
.menu button:hover, .menu button:focus-visible { background: #334031; outline: none; }
.menu button[aria-selected='true'] { color: var(--accent); background: #33402e; }
.menu small { display: block; margin-top: 3px; color: var(--muted); font-size: 11px; font-weight: 500; }
</style>
