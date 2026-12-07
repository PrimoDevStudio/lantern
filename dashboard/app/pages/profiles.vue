<script setup lang="ts">
import type { Profile } from '~/composables/useApi'

definePageMeta({ layout: false })

useHead({ title: 'Who is watching?' })
const api = useApi()
const profiles = ref<Profile[]>([])
const needsSetup = ref(false)
const demo = ref(false)
const picked = ref<Profile | null>(null)
const pin = ref('')
const error = ref('')
const name = ref('')
const newPin = ref('')
const busy = ref(false)

onMounted(async () => {
  const info = await api.get<{ needsSetup: boolean, demo?: boolean }>('/api/server', { auth: false })
  needsSetup.value = info.needsSetup
  demo.value = !!info.demo
  if (!info.needsSetup) profiles.value = await api.get<Profile[]>('/api/profiles', { auth: false })
})

async function enter(p: Profile, code = '') {
  error.value = ''
  busy.value = true
  try {
    const res = await api.post<{ profile: Profile }>(`/api/profiles/${p.id}/login`, { pin: code, device: navigator.userAgent.slice(0, 80) }, { auth: false })
    useState('me').value = res.profile
    await navigateTo('/')
  } catch (e: any) {
    error.value = e.message
    pin.value = ''
  } finally {
    busy.value = false
  }
}

function choose(p: Profile) {
  if (p.hasPin) {
    picked.value = p
    pin.value = ''
    error.value = ''
    nextTick(() => document.getElementById('pin')?.focus())
  } else {
    enter(p)
  }
}

watch(pin, (v) => {
  pin.value = v.replace(/\D/g, '').slice(0, 4)
  if (pin.value.length === 4 && picked.value) enter(picked.value, pin.value)
})

async function setup() {
  error.value = ''
  try {
    const res = await api.post<{ profile: Profile }>('/api/setup', { name: name.value, pin: newPin.value }, { auth: false })
    useState('me').value = res.profile
    await navigateTo('/')
  } catch (e: any) {
    error.value = e.message
  }
}
</script>

<template>
  <main class="who">
    <template v-if="needsSetup">
      <span class="brand">Lantern</span>
      <h1>Set up your server</h1>
      <p class="muted">Start with your own profile. Add the rest of the household afterwards.</p>
      <form class="setup" @submit.prevent="setup">
        <label class="field"><span>Your name</span><input v-model="name" class="input" autocomplete="name" required></label>
        <label class="field"><span>PIN <span class="faint">(optional, four digits)</span></span><input v-model="newPin" class="input" inputmode="numeric" maxlength="4" autocomplete="off"></label>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <button class="btn solid">Continue</button>
      </form>
    </template>

    <template v-else-if="picked">
      <div class="avatar big" :style="{ background: picked.color }">{{ picked.name[0] }}</div>
      <h1>{{ picked.name }}</h1>
      <label for="pin" class="muted">Enter your PIN</label>
      <input id="pin" v-model="pin" class="pin" inputmode="numeric" autocomplete="off" type="password" maxlength="4" :disabled="busy">
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="btn small quiet" type="button" @click="picked = null">Back</button>
    </template>

    <template v-else>
      <h1>Who is watching?</h1>
      <div class="list">
        <button v-for="p in profiles" :key="p.id" type="button" class="profile" @click="choose(p)">
          <span class="avatar" :style="{ background: p.color }">{{ p.name[0] }}</span>
          <span class="name">{{ p.name }}</span>
          <span v-if="p.hasPin" class="faint lock">PIN</span>
        </button>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="demo" class="muted demo">A public demo with generated sample videos. Watch history resets at 03:00 UTC.</p>
    </template>
  </main>
</template>

<style scoped>
.who { min-height: 100vh; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 18px; padding: 24px; text-align: center; }
.brand { font-weight: 800; font-size: 22px; }
h1 { font-size: 34px; font-weight: 800; }
.list { display: flex; gap: 28px; flex-wrap: wrap; justify-content: center; margin-top: 12px; }
.profile { background: none; border: 0; display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 6px; border-radius: 16px; }
.avatar { width: 112px; height: 112px; border-radius: 22px; display: flex; align-items: center; justify-content: center; font-size: 44px; font-weight: 800; color: #fff; transition: transform 0.15s; }
.profile:hover .avatar, .profile:focus-visible .avatar { transform: scale(1.05); box-shadow: 0 0 0 3px var(--ink); }
.name { font-weight: 700; font-size: 16px; }
.lock { font-size: 12px; margin-top: -6px; }
.demo { max-width: 360px; font-size: 14px; margin-top: 18px; }
.big { width: 88px; height: 88px; font-size: 36px; }
.pin { width: 180px; height: 56px; text-align: center; font-size: 28px; letter-spacing: 16px; border-radius: 12px; border: 1px solid var(--line); background: var(--raise); }
.setup { display: flex; flex-direction: column; gap: 14px; width: 100%; max-width: 340px; text-align: left; }
.field { display: flex; flex-direction: column; gap: 6px; font-weight: 600; }
.setup .btn { justify-content: center; }
</style>
