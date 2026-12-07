<script setup lang="ts">
const route = useRoute()
const router = useRouter()
const api = useApi()
const { me, load } = useMe()
const status = ref<{ name: string; counts: { films: number; series: number; episodes: number }; scan: { running?: boolean; last?: string } } | null>(null)
const query = ref(typeof route.query.q === 'string' ? route.query.q : '')
const scanning = ref(false)

async function refreshStatus() {
  status.value = await api.get('/api/status').catch(() => null)
}
onMounted(() => {
  load().catch(() => {})
  refreshStatus()
})

const links = [
  { to: '/', label: 'Home', icon: 'M3 10.5 12 3l9 7.5M5 9.5V21h14V9.5' },
  { to: '/continue', label: 'Continue', icon: 'M3 5h18v12H3zM8 21h8M12 17v4M10 8.5v5l4.5-2.5z' },
  { to: '/series', label: 'Series', icon: 'M4 7h16v13H4zM8 3l4 4 4-4' },
  { to: '/films', label: 'Films', icon: 'M4 3h16v18H4zM8 3v18M16 3v18M4 8h4M4 12h4M4 16h4M16 8h4M16 12h4M16 16h4' },
]
function active(to: string) {
  return to === '/' ? route.path === '/' : route.path.startsWith(to)
}
const crumb = computed(() => {
  if (route.path === '/') return 'Home'
  if (route.path.startsWith('/continue')) return 'Continue watching'
  if (route.path.startsWith('/series')) return 'Series'
  if (route.path.startsWith('/films')) return 'Films'
  if (route.path.startsWith('/search')) return 'Search'
  if (route.path.startsWith('/settings')) return 'Settings'
  return ''
})

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(query, q => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    const term = q.trim()
    if (term) router.replace({ path: '/search', query: { q: term } })
    else if (route.path === '/search') router.replace('/')
  }, 250)
})
watch(() => route.path, p => { if (p !== '/search') query.value = '' })

async function rescan() {
  scanning.value = true
  try {
    await api.post('/api/scan')
    setTimeout(async () => { await refreshStatus(); scanning.value = false; refreshNuxtData() }, 2500)
  } catch { scanning.value = false }
}
</script>

<template>
  <div class="shell">
    <aside class="side">
      <NuxtLink to="/" class="brand">
        <img src="/favicon.svg" alt="" width="34" height="34">
        <span>Lantern<small>Your films and series</small></span>
      </NuxtLink>
      <nav class="nav" aria-label="Library">
        <NuxtLink v-for="l in links" :key="l.to" :to="l.to" class="nav-item" :class="{ on: active(l.to) }" :aria-current="active(l.to) ? 'page' : undefined">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="l.icon" /></svg>
          <span>{{ l.label }}</span>
          <em v-if="l.to === '/series' && status">{{ status.counts.series }}</em>
          <em v-else-if="l.to === '/films' && status">{{ status.counts.films }}</em>
        </NuxtLink>
        <NuxtLink to="/search" class="nav-item mobile-only" :class="{ on: active('/search') }">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
          <span>Search</span>
        </NuxtLink>
      </nav>
      <div class="side-foot">
        <div class="server">
          <span class="live" :class="{ off: !status }" />
          <div>
            <strong>{{ status ? status.name : 'Connecting' }}</strong>
            <span v-if="status">{{ status.counts.series }} series, {{ status.counts.films }} films</span>
          </div>
        </div>
        <NuxtLink v-if="me" to="/settings" class="who">
          <span class="avatar" :style="{ background: me.color }">{{ me.name[0] }}</span>
          <span><strong>{{ me.name }}</strong><small>Settings and profiles</small></span>
        </NuxtLink>
      </div>
    </aside>

    <div class="main">
      <header class="top">
        <div class="crumb">
          <NuxtLink to="/" class="mobile-brand"><img src="/favicon.svg" alt="" width="26" height="26">Lantern</NuxtLink>
          <span class="desktop">Library</span>
          <svg class="desktop" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
          <strong class="desktop">{{ crumb }}</strong>
        </div>
        <div class="tools">
          <label class="search">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
            <input v-model="query" type="search" placeholder="Search your library" aria-label="Search your library">
          </label>
          <button v-if="me?.admin" type="button" class="icon" :disabled="scanning" title="Look for new files now" aria-label="Look for new files now" @click="rescan">
            <svg :class="{ spin: scanning }" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.6-6.4M21 4v5h-5" /></svg>
          </button>
          <NuxtLink v-if="me" to="/settings" class="avatar mobile-only" :style="{ background: me.color }" :aria-label="`Settings for ${me.name}`">{{ me.name[0] }}</NuxtLink>
        </div>
      </header>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.shell { display: flex; min-height: 100vh; background: linear-gradient(90deg, var(--side) 250px, var(--bg) 250px); }
.side { width: 250px; flex: 0 0 250px; position: sticky; top: 0; height: 100vh; padding: 28px 18px 20px; background: var(--side); border-right: 1px solid #29312b; display: flex; flex-direction: column; gap: 40px; }
.brand { display: flex; align-items: center; gap: 11px; padding: 0 10px; font: 700 21px/1 var(--display); letter-spacing: -0.03em; }
.brand img { border-radius: 10px; }
.brand small { display: block; font: 500 11.5px/1.5 var(--sans); letter-spacing: 0; color: var(--faint); margin-top: 3px; }
.nav { display: grid; gap: 4px; }
.nav-item { display: flex; align-items: center; gap: 13px; height: 44px; padding: 0 13px; border-radius: 10px; color: #aeb9ad; font-weight: 600; transition: background 0.15s, color 0.15s; }
.nav-item:hover { color: var(--ink); background: #232b25; }
.nav-item.on { color: var(--accent); background: #273226; }
.nav-item em { margin-left: auto; font-style: normal; font-size: 12px; color: var(--faint); }
.side-foot { margin-top: auto; display: grid; gap: 10px; }
.server { display: flex; gap: 11px; align-items: center; padding: 14px; border-radius: 12px; background: #1d241e; border: 1px solid #323d33; }
.server strong { display: block; font-size: 13.5px; }
.server span:not(.live) { display: block; font-size: 12px; color: var(--muted); margin-top: 2px; }
.live { width: 8px; height: 8px; flex-shrink: 0; border-radius: 50%; background: var(--accent); box-shadow: 0 0 0 4px #d7f17622; }
.live.off { background: var(--faint); box-shadow: none; }
.who { display: flex; align-items: center; gap: 11px; padding: 10px 12px; border-radius: 12px; }
.who:hover { background: #232b25; }
.who strong { display: block; font-size: 13.5px; }
.who small { display: block; font-size: 12px; color: var(--muted); }
.avatar { width: 34px; height: 34px; border-radius: 50%; display: grid; place-items: center; font-weight: 700; color: #fff; flex-shrink: 0; }

.main { flex: 1; min-width: 0; }
.top { height: 76px; display: flex; align-items: center; justify-content: space-between; gap: 18px; padding: 0 var(--gutter); border-bottom: 1px solid #262e28; }
.crumb { display: flex; align-items: center; gap: 10px; color: var(--faint); font-size: 13px; }
.crumb strong { color: var(--ink); font-weight: 600; }
.mobile-brand { display: none; align-items: center; gap: 8px; font: 700 17px var(--display); color: var(--ink); }
.mobile-brand img { border-radius: 8px; }
.tools { display: flex; align-items: center; gap: 10px; }
.search { height: 40px; width: min(300px, 34vw); display: flex; align-items: center; gap: 9px; padding: 0 12px; border-radius: 10px; border: 1px solid var(--line-2); background: var(--raise); color: var(--muted); }
.search:focus-within { border-color: #829c49; }
.search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; font-size: 13.5px; color: var(--ink); }
.search input::placeholder { color: var(--faint); }
.icon { width: 40px; height: 40px; border-radius: 10px; border: 1px solid var(--line-2); background: var(--raise); color: var(--soft); display: grid; place-items: center; }
.icon:hover:not(:disabled) { color: var(--accent); border-color: #7f9461; }
.spin { animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
.mobile-only { display: none; }

@media (max-width: 1100px) {
  .side { width: 214px; flex-basis: 214px; }
  .shell { background: linear-gradient(90deg, var(--side) 214px, var(--bg) 214px); }
}
@media (max-width: 760px) {
  .shell { display: block; background: var(--bg); }
  .side { position: fixed; z-index: 30; top: auto; bottom: 0; left: 0; right: 0; width: auto; height: auto; padding: 6px 8px max(6px, env(safe-area-inset-bottom)); background: rgba(21, 28, 23, 0.94); backdrop-filter: blur(12px); border: 0; border-top: 1px solid #36423a; }
  .brand, .side-foot { display: none; }
  .nav { display: flex; justify-content: space-around; gap: 0; }
  .nav-item { flex: 1; height: 52px; flex-direction: column; justify-content: center; gap: 3px; padding: 0 2px; font-size: 11px; }
  .nav-item em { display: none; }
  .nav-item.mobile-only { display: flex; }
  .main { padding-bottom: 70px; }
  .top { height: 60px; }
  .desktop, .search { display: none; }
  .mobile-brand, .avatar.mobile-only { display: flex; }
  .avatar.mobile-only { display: grid; }
}
</style>
