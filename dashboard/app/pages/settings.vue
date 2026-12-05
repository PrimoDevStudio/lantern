<script setup lang="ts">
import type { Profile } from '~/composables/useApi'

useHead({ title: 'Settings' })
const api = useApi()
const { me, load } = useMe()
const profiles = ref<Profile[]>([])
const status = ref<any>(null)
const newName = ref('')
const newPin = ref('')
const error = ref('')
const saved = ref(false)

const languages = [
  ['en', 'English'], ['fr', 'French'], ['de', 'German'], ['es', 'Spanish'], ['it', 'Italian'], ['pt', 'Portuguese'],
  ['nl', 'Dutch'], ['ja', 'Japanese'], ['ko', 'Korean'], ['zh', 'Chinese'], ['sv', 'Swedish'], ['th', 'Thai'],
]
const bitrates = [[0, 'Original quality'], [12000000, 'Up to 12 Mbps'], [6000000, 'Up to 6 Mbps'], [3000000, 'Up to 3 Mbps, 720p'], [1500000, 'Up to 1.5 Mbps, 480p']]

async function refresh() {
  await load()
  profiles.value = await api.get<Profile[]>('/api/profiles', { auth: false })
  status.value = await api.get('/api/status')
}
onMounted(refresh)

async function savePrefs() {
  me.value = await api.put<Profile>('/api/me/prefs', me.value!.prefs)
  saved.value = true
  setTimeout(() => (saved.value = false), 1500)
}

async function addProfile() {
  error.value = ''
  try {
    await api.post('/api/profiles', { name: newName.value, pin: newPin.value })
    newName.value = ''
    newPin.value = ''
    await refresh()
  } catch (e: any) {
    error.value = e.message
  }
}

async function removeProfile(p: Profile) {
  if (!confirm(`Remove ${p.name}? Their watch history is deleted too.`)) return
  await api.del(`/api/profiles/${p.id}`)
  await refresh()
}

async function scan() {
  await api.post('/api/scan')
  setTimeout(refresh, 1500)
}

async function switchProfile() {
  await api.post('/api/logout', {}, { auth: false })
  me.value = null
  await navigateTo('/profiles')
}
</script>

<template>
  <div>
    <AppHeader />
    <main v-if="me" class="wrap page">
      <div class="head">
        <h1>Settings</h1>
        <button class="btn small quiet" type="button" @click="switchProfile">Switch profile</button>
      </div>

      <section class="card">
        <h2>Playback for {{ me.name }}</h2>
        <div class="grid">
          <label class="field"><span>Preferred audio</span>
            <select v-model="me.prefs!.audioLang" class="select full"><option v-for="[c, n] in languages" :key="c" :value="c">{{ n }}</option></select>
          </label>
          <label class="field"><span>Subtitle language</span>
            <select v-model="me.prefs!.subtitleLang" class="select full"><option v-for="[c, n] in languages" :key="c" :value="c">{{ n }}</option></select>
          </label>
          <label class="field"><span>Quality away from home</span>
            <select v-model.number="me.prefs!.maxBitrate" class="select full"><option v-for="[v, n] in bitrates" :key="v" :value="v">{{ n }}</option></select>
          </label>
        </div>
        <label class="check"><input v-model="me.prefs!.subtitlesOn" type="checkbox"> Turn subtitles on by default</label>
        <p class="faint small">Forced subtitles, for scenes in another language, always show when they match your audio.</p>
        <div><button class="btn small solid" type="button" @click="savePrefs">{{ saved ? 'Saved' : 'Save' }}</button></div>
      </section>

      <section class="card">
        <h2>Profiles</h2>
        <ul class="profiles">
          <li v-for="p in profiles" :key="p.id">
            <span class="avatar" :style="{ background: p.color }">{{ p.name[0] }}</span>
            <span class="pname">{{ p.name }}<span v-if="p.hasPin" class="faint small"> PIN</span></span>
            <button v-if="me.admin && p.id !== me.id" class="btn small quiet" type="button" @click="removeProfile(p)">Remove</button>
          </li>
        </ul>
        <form v-if="me.admin" class="add" @submit.prevent="addProfile">
          <input v-model="newName" class="input" placeholder="Name" aria-label="New profile name">
          <input v-model="newPin" class="input pin" placeholder="PIN (optional)" inputmode="numeric" maxlength="4" aria-label="PIN">
          <button class="btn small solid">Add profile</button>
        </form>
        <p v-if="error" class="error">{{ error }}</p>
      </section>

      <section v-if="status" class="card">
        <h2>Server</h2>
        <dl class="facts">
          <div><dt>Name</dt><dd>{{ status.name }}</dd></div>
          <div><dt>Version</dt><dd>{{ status.version }}</dd></div>
          <div><dt>Library</dt><dd>{{ status.counts.series }} series, {{ status.counts.episodes }} episodes, {{ status.counts.films }} films</dd></div>
          <div><dt>Video conversion</dt><dd>{{ status.encoder.label }}</dd></div>
          <div><dt>Memory in use</dt><dd>{{ status.memoryMb }} MB</dd></div>
          <div><dt>Last scan</dt><dd>{{ status.scan.running ? 'Scanning now' : status.scan.lastScan.startsWith('0001') ? 'Not yet' : ago(status.scan.lastScan) }}</dd></div>
          <div><dt>Playing now</dt><dd>{{ status.sessions.length ? status.sessions.map((s: any) => s.mode).join(', ') : 'Nothing is being converted' }}</dd></div>
        </dl>
        <div v-if="me.admin"><button class="btn small quiet" type="button" @click="scan">Scan for new files</button></div>
      </section>
    </main>
  </div>
</template>

<style scoped>
.page { padding-top: 12px; padding-bottom: 56px; display: flex; flex-direction: column; gap: 22px; max-width: 900px; }
.head { display: flex; justify-content: space-between; align-items: center; }
h1 { font-size: 30px; font-weight: 800; }
h2 { font-size: 18px; }
.card { background: var(--raise); border: 1px solid var(--line); border-radius: 16px; padding: 22px; display: flex; flex-direction: column; gap: 16px; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 14px; }
.field { display: flex; flex-direction: column; gap: 6px; font-weight: 600; }
.full { width: 100%; background: var(--bg); }
.check { display: flex; gap: 10px; align-items: center; }
.check input { width: 18px; height: 18px; accent-color: var(--accent); }
.small { font-size: 13px; }
.profiles { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
.profiles li { display: flex; align-items: center; gap: 12px; }
.avatar { width: 38px; height: 38px; border-radius: 10px; display: flex; align-items: center; justify-content: center; font-weight: 800; color: #fff; }
.pname { flex: 1; font-weight: 600; }
.add { display: flex; gap: 8px; flex-wrap: wrap; }
.add .input { flex: 1 1 180px; background: var(--bg); }
.add .pin { flex: 0 1 160px; }
.facts { margin: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 14px; }
.facts dt { color: var(--muted); font-size: 12.5px; }
.facts dd { margin: 2px 0 0; font-weight: 600; }
</style>
