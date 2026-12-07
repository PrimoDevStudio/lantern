<script setup lang="ts">
import type Hls from 'hls.js'
import type { Item } from '~/composables/useApi'

definePageMeta({ layout: false })

interface Track { id: string; label: string; language: string; forced?: boolean; default?: boolean; url: string }
interface Audio { index: number; label: string; language: string; codec: string; channels: number }
interface Play {
  mode: 'direct' | 'remux' | 'transcode'
  reason: string
  url: string
  session?: string
  offset: number
  start: number
  duration: number
  audioIndex: number
  audio: Audio[]
  subtitles: Track[]
  next?: Item
}

const route = useRoute()
const router = useRouter()
const api = useApi()
const { me, load: loadMe } = useMe()

const item = ref<Item | null>(null)
const play = ref<Play | null>(null)
const video = ref<HTMLVideoElement | null>(null)
const error = ref('')
const loading = ref(true)
const playing = ref(false)
const position = ref(0) // absolute seconds in the file
const buffered = ref(0)
const volume = ref(1)
const muted = ref(false)
const showControls = ref(true)
const menu = ref<'' | 'subs' | 'audio'>('')
const subtitle = ref<string>('')
const scrubbing = ref(false)
const scrubAt = ref(0)
const nextCountdown = ref(0)
const fullscreen = ref(false)

let hls: Hls | null = null
let hideTimer: ReturnType<typeof setTimeout> | undefined
let saveTimer: ReturnType<typeof setInterval> | undefined
let countdownTimer: ReturnType<typeof setInterval> | undefined
let lastSaved = -1

const total = computed(() => play.value?.duration || item.value?.probe.duration || 0)
const title = computed(() => (item.value?.kind === 'episode' ? item.value.seriesTitle : item.value?.title) || '')
const subtitleLine = computed(() => {
  const it = item.value
  if (!it) return ''
  return it.kind === 'episode' ? `S${it.season} E${it.episode}. ${it.title}` : [it.year, quality(it)].filter(Boolean).join(', ')
})

// What this browser can decode, so the server only converts when it must.
function caps() {
  const v = document.createElement('video')
  const ms = (window as any).MediaSource || (window as any).ManagedMediaSource
  const ok = (type: string) => !!(v.canPlayType(type) || (ms && ms.isTypeSupported?.(type)))
  const videoCodecs = ['h264']
  if (ok('video/mp4; codecs="hvc1.1.6.L120.90"') || ok('video/mp4; codecs="hev1.1.6.L120.90"')) videoCodecs.push('hevc')
  if (ok('video/webm; codecs="vp9"')) videoCodecs.push('vp9')
  if (ok('video/mp4; codecs="av01.0.08M.08"')) videoCodecs.push('av1')
  const audioCodecs = ['aac', 'mp3']
  if (ok('audio/webm; codecs="opus"') || ok('audio/mp4; codecs="opus"')) audioCodecs.push('opus')
  if (ok('audio/flac') || ok('audio/mp4; codecs="flac"')) audioCodecs.push('flac')
  if (ok('audio/mp4; codecs="ac-3"')) audioCodecs.push('ac3')
  if (ok('audio/mp4; codecs="ec-3"')) audioCodecs.push('eac3')
  const containers = ['mp4']
  if (v.canPlayType('video/webm')) containers.push('webm')
  return {
    containers,
    videoCodecs,
    audioCodecs,
    hdr: window.matchMedia?.('(dynamic-range: high)').matches || false,
    maxHeight: 0,
  }
}

async function start(offset?: number, audioIndex?: number) {
  loading.value = true
  error.value = ''
  try {
    const body: Record<string, unknown> = { caps: caps() }
    if (offset !== undefined) body.offset = offset
    if (audioIndex !== undefined) body.audioIndex = audioIndex
    if (play.value?.session) body.replace = play.value.session
    const res = await api.post<Play>(`/api/items/${route.params.id}/play`, body)
    play.value = res
    await attach(res)
  } catch (e: any) {
    error.value = e.message
    loading.value = false
  }
}

async function attach(p: Play) {
  const el = video.value!
  hls?.destroy()
  hls = null
  // hls.js wherever Media Source works, which is every desktop browser and
  // Android. Native HLS is the fallback for iPhone Safari. Chrome's own HLS
  // support is newer and rejects some converted streams that hls.js plays.
  const { default: Hls } = p.mode === 'direct' ? { default: null } : await import('hls.js')
  const native = p.mode !== 'direct' && !Hls?.isSupported() && el.canPlayType('application/vnd.apple.mpegurl') !== ''
  if (p.mode === 'direct' || native) {
    el.src = p.url
  } else {
    if (!Hls?.isSupported()) {
      error.value = 'This browser cannot play converted video.'
      return
    }
    hls = new Hls({ startPosition: p.start, maxBufferLength: 30, backBufferLength: 60 })
    hls.on(Hls.Events.ERROR, (_e, data) => {
      if (!data.fatal) return
      if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
        hls?.recoverMediaError()
      } else {
        recover()
      }
    })
    hls.loadSource(p.url)
    hls.attachMedia(el)
  }
  el.addEventListener('loadedmetadata', () => {
    if (p.start > 0 && (p.mode === 'direct' || native)) el.currentTime = p.start
    el.play().catch(() => { playing.value = false })
    loading.value = false
    applySubtitle()
  }, { once: true })
}

// Bring playback back after the server session ended, e.g. the tab slept.
async function recover() {
  const at = position.value
  play.value = play.value ? { ...play.value, session: undefined } : null
  await start(at, play.value?.audioIndex)
}

function onTime() {
  const el = video.value
  if (!el || !play.value) return
  position.value = play.value.offset + el.currentTime
  if (el.buffered.length) buffered.value = play.value.offset + el.buffered.end(el.buffered.length - 1)
  maybeOfferNext()
}

function seekTo(target: number) {
  const p = play.value
  const el = video.value
  if (!p || !el) return
  target = Math.max(0, Math.min(total.value - 1, target))
  if (p.mode === 'direct') {
    el.currentTime = target
    return
  }
  const rel = target - p.offset
  const end = el.seekable.length ? el.seekable.end(el.seekable.length - 1) : 0
  // Inside what the server has produced: seek locally. Otherwise ask for a
  // new session starting there.
  if (rel >= 0 && rel <= end - 2) {
    el.currentTime = rel
  } else {
    position.value = target
    start(target, p.audioIndex)
  }
}

function toggle() {
  const el = video.value
  if (!el) return
  el.paused ? el.play() : el.pause()
}

async function save(force = false) {
  if (!item.value || !play.value || position.value <= 0) return
  if (!force && Math.abs(position.value - lastSaved) < 5) return
  lastSaved = position.value
  await api.post(`/api/items/${item.value.id}/progress`, { position: position.value, duration: total.value }).catch(() => {})
}

function saveOnLeave() {
  if (!item.value || position.value <= 0) return
  const blob = new Blob([JSON.stringify({ position: position.value, duration: total.value })], { type: 'application/json' })
  navigator.sendBeacon(`/api/items/${item.value.id}/progress`, blob)
}

function applySubtitle() {
  const el = video.value
  if (!el) return
  for (const t of Array.from(el.textTracks)) {
    t.mode = t.label === subtitleLabel(subtitle.value) ? 'showing' : 'disabled'
  }
}

function subtitleLabel(id: string) {
  return play.value?.subtitles.find(s => s.id === id)?.label || ''
}

async function chooseSubtitle(id: string) {
  subtitle.value = id
  menu.value = ''
  await nextTick()
  applySubtitle()
  const track = play.value?.subtitles.find(s => s.id === id)
  const prefs = { ...(me.value?.prefs || { subtitleLang: 'en', audioLang: 'en', maxBitrate: 0, subtitlesOn: false }) }
  prefs.subtitlesOn = !!id
  if (track) prefs.subtitleLang = track.language
  me.value = await api.put('/api/me/prefs', prefs)
}

async function chooseAudio(index: number) {
  menu.value = ''
  if (index === play.value?.audioIndex) return
  const a = play.value?.audio.find(x => x.index === index)
  if (a && me.value?.prefs) {
    me.value = await api.put('/api/me/prefs', { ...me.value.prefs, audioLang: a.language })
  }
  await start(position.value, index)
}

function pickInitialSubtitle(p: Play) {
  const prefs = me.value?.prefs
  const forced = p.subtitles.find(s => s.forced && langMatch(s.language, prefs?.audioLang || 'en'))
  if (prefs?.subtitlesOn) {
    const match = p.subtitles.find(s => !s.forced && langMatch(s.language, prefs.subtitleLang))
    subtitle.value = match?.id || forced?.id || ''
  } else {
    subtitle.value = forced?.id || ''
  }
}

function langMatch(a: string, b: string) {
  const two: Record<string, string> = { eng: 'en', fra: 'fr', fre: 'fr', deu: 'de', ger: 'de', spa: 'es', ita: 'it', por: 'pt', nld: 'nl', jpn: 'ja' }
  const n = (x: string) => two[x.toLowerCase()] || x.toLowerCase()
  return n(a) === n(b)
}

function maybeOfferNext() {
  const n = play.value?.next
  if (!n || !total.value) return
  const remaining = total.value - position.value
  if (remaining <= 20 && remaining > 0 && !countdownTimer && !scrubbing.value) {
    nextCountdown.value = Math.ceil(remaining)
    countdownTimer = setInterval(() => {
      nextCountdown.value--
      if (nextCountdown.value <= 0) goNext()
    }, 1000)
  }
}

function cancelNext() {
  clearInterval(countdownTimer)
  countdownTimer = undefined
  nextCountdown.value = -1
}

async function goNext() {
  const n = play.value?.next
  clearInterval(countdownTimer)
  countdownTimer = undefined
  await save(true)
  if (n) await router.replace(`/watch/${n.id}`)
}

function poke() {
  showControls.value = true
  clearTimeout(hideTimer)
  hideTimer = setTimeout(() => {
    if (playing.value && !menu.value && !scrubbing.value) showControls.value = false
  }, 3000)
}

function onKey(e: KeyboardEvent) {
  if ((e.target as HTMLElement).closest('input, select')) return
  const map: Record<string, () => void> = {
    ' ': toggle, k: toggle,
    ArrowLeft: () => seekTo(position.value - 5), ArrowRight: () => seekTo(position.value + 5),
    j: () => seekTo(position.value - 10), l: () => seekTo(position.value + 10),
    ArrowUp: () => setVolume(volume.value + 0.1), ArrowDown: () => setVolume(volume.value - 0.1),
    m: () => { muted.value = !muted.value; video.value!.muted = muted.value },
    f: toggleFullscreen,
    c: () => chooseSubtitle(subtitle.value ? '' : (play.value?.subtitles.find(s => !s.forced)?.id || '')),
    n: () => { if (play.value?.next) goNext() },
    Escape: () => { if (menu.value) menu.value = ''; else if (!document.fullscreenElement) back() },
  }
  const fn = map[e.key]
  if (fn) {
    e.preventDefault()
    fn()
    poke()
  }
}

function setVolume(v: number) {
  volume.value = Math.max(0, Math.min(1, v))
  if (video.value) video.value.volume = volume.value
  try { localStorage.setItem('lantern.volume', String(volume.value)) } catch { /* private mode */ }
}

async function toggleFullscreen() {
  if (document.fullscreenElement) await document.exitFullscreen()
  else await document.getElementById('player')?.requestFullscreen()
}

async function pip() {
  const el = video.value as any
  if (document.pictureInPictureElement) await document.exitPictureInPicture()
  else await el?.requestPictureInPicture?.()
}

function back() {
  const it = item.value
  if (it?.seriesId) router.push(`/series/${it.seriesId}`)
  else if (it) router.push(`/films/${it.id}`)
  else router.push('/')
}

function scrubFrom(e: PointerEvent) {
  const bar = (e.currentTarget as HTMLElement).getBoundingClientRect()
  return Math.max(0, Math.min(1, (e.clientX - bar.left) / bar.width)) * total.value
}

function onScrubDown(e: PointerEvent) {
  scrubbing.value = true;
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  scrubAt.value = scrubFrom(e)
}
function onScrubMove(e: PointerEvent) {
  if (scrubbing.value) scrubAt.value = scrubFrom(e)
}
function onScrubUp() {
  if (!scrubbing.value) return
  scrubbing.value = false
  seekTo(scrubAt.value)
}

function onVisibility() {
  if (document.hidden) {
    save(true)
  } else if (play.value?.session && video.value?.paused === false) {
    // A phone or laptop that slept may have lost its session.
    fetch(`/hls/${play.value.session}/index.m3u8`, { method: 'GET', credentials: 'same-origin' })
      .then(r => { if (r.status === 404) recover() })
  }
}

onMounted(async () => {
  try { volume.value = Number(localStorage.getItem('lantern.volume') ?? 1) } catch { /* private mode */ }
  await loadMe().catch(() => {})
  item.value = await api.get<Item>(`/api/items/${route.params.id}`)
  useHead({ title: `${title.value} ${item.value.kind === 'episode' ? subtitleLine.value : ''}` })
  const from = route.query.from !== undefined ? Number(route.query.from) : undefined
  await start(from)
  if (play.value) pickInitialSubtitle(play.value)
  if (video.value) video.value.volume = volume.value
  saveTimer = setInterval(() => { if (playing.value) save() }, 10000)
  window.addEventListener('keydown', onKey)
  window.addEventListener('pagehide', saveOnLeave)
  document.addEventListener('visibilitychange', onVisibility)
  document.addEventListener('fullscreenchange', () => { fullscreen.value = !!document.fullscreenElement })
  if ('mediaSession' in navigator && item.value) {
    navigator.mediaSession.metadata = new MediaMetadata({ title: item.value.kind === 'episode' ? subtitleLine.value : title.value, artist: title.value })
    navigator.mediaSession.setActionHandler('seekbackward', () => seekTo(position.value - 10))
    navigator.mediaSession.setActionHandler('seekforward', () => seekTo(position.value + 10))
    navigator.mediaSession.setActionHandler('nexttrack', play.value?.next ? goNext : null)
  }
  poke()
})

onBeforeUnmount(() => {
  save(true)
  // Best effort; the server also stops sessions nobody is using.
  if (play.value?.session) fetch(`/api/sessions/${play.value.session}`, { method: 'DELETE', keepalive: true, credentials: 'same-origin' }).catch(() => {})
  hls?.destroy()
  clearInterval(saveTimer)
  clearInterval(countdownTimer)
  clearTimeout(hideTimer)
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('pagehide', saveOnLeave)
  document.removeEventListener('visibilitychange', onVisibility)
})

watch(() => route.params.id, () => { window.location.reload() })
</script>

<template>
  <div id="player" class="player" :class="{ idle: !showControls }" @pointermove="poke" @click.self="toggle">
    <video
      ref="video"
      class="video"
      playsinline
      crossorigin="use-credentials"
      @click="toggle"
      @play="playing = true; poke()"
      @pause="playing = false; showControls = true; save(true)"
      @timeupdate="onTime"
      @waiting="loading = true"
      @playing="loading = false"
      @ended="play?.next ? goNext() : save(true)"
    >
      <track v-for="t in play?.subtitles || []" :key="`${play?.session}-${t.id}`" kind="subtitles" :label="t.label" :srclang="t.language" :src="t.url">
    </video>

    <div v-if="loading && !error" class="spinner" role="status" aria-label="Loading" />
    <div v-if="error" class="error-box" role="alert">
      <p>{{ error }}</p>
      <div class="row-actions">
        <button class="btn small" type="button" @click="start(position)">Try again</button>
        <button class="btn small quiet" type="button" @click="back">Back</button>
      </div>
    </div>

    <div class="top" :class="{ hidden: !showControls }">
      <button class="round" type="button" aria-label="Back" @click="back">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m15 6-6 6 6 6" /></svg>
      </button>
      <div class="titles">
        <span class="t1">{{ title }}</span>
        <span class="t2">{{ item?.kind === 'episode' ? subtitleLine : '' }}</span>
      </div>
    </div>

    <div v-if="play?.next && nextCountdown > 0" class="next-card">
      <span class="muted small">Next episode in {{ nextCountdown }}</span>
      <strong>S{{ play.next.season }} E{{ play.next.episode }}. {{ play.next.title }}</strong>
      <div class="row-actions">
        <button class="btn small solid" type="button" @click="goNext">Play now</button>
        <button class="btn small quiet" type="button" @click="cancelNext">Keep watching</button>
      </div>
    </div>

    <div class="bottom" :class="{ hidden: !showControls }">
      <div class="scrub" role="slider" tabindex="0" aria-label="Position" :aria-valuemin="0" :aria-valuemax="Math.round(total)"
        :aria-valuenow="Math.round(position)" :aria-valuetext="`${clock(position)} of ${clock(total)}`"
        @pointerdown="onScrubDown" @pointermove="onScrubMove" @pointerup="onScrubUp" @pointercancel="scrubbing = false">
        <div class="track">
          <span class="buf" :style="{ width: `${(buffered / (total || 1)) * 100}%` }" />
          <span class="done" :style="{ width: `${((scrubbing ? scrubAt : position) / (total || 1)) * 100}%` }" />
        </div>
        <span v-if="scrubbing" class="tip" :style="{ left: `${(scrubAt / (total || 1)) * 100}%` }">{{ clock(scrubAt) }}</span>
      </div>
      <div class="controls">
        <button class="ctl" type="button" :aria-label="playing ? 'Pause' : 'Play'" @click="toggle">
          <svg v-if="playing" width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="5" width="4" height="14" rx="1" /><rect x="14" y="5" width="4" height="14" rx="1" /></svg>
          <svg v-else width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4v16l13-8z" /></svg>
        </button>
        <button class="ctl" type="button" aria-label="Back 10 seconds" @click="seekTo(position - 10)">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 12a8 8 0 1 0 2.4-5.7" /><path d="M4 4v4h4" /></svg>
        </button>
        <button class="ctl" type="button" aria-label="Forward 10 seconds" @click="seekTo(position + 10)">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.4-5.7" /><path d="M20 4v4h-4" /></svg>
        </button>
        <span class="time">{{ clock(position) }} <span class="faint">/ {{ clock(total) }}</span></span>
        <span class="mode faint">{{ play?.reason }}</span>
        <div class="spacer" />
        <input class="vol" type="range" min="0" max="1" step="0.05" :value="volume" aria-label="Volume" @input="setVolume(Number(($event.target as HTMLInputElement).value))">
        <div class="menu-wrap">
          <button class="pill" type="button" :aria-expanded="menu === 'subs'" @click="menu = menu === 'subs' ? '' : 'subs'">
            Subtitles: {{ subtitle ? (play?.subtitles.find(s => s.id === subtitle)?.language || '').toUpperCase().slice(0, 3) : 'Off' }}
          </button>
          <div v-if="menu === 'subs'" class="menu" role="menu">
            <button type="button" role="menuitemradio" :aria-checked="!subtitle" @click="chooseSubtitle('')">Off</button>
            <button v-for="t in play?.subtitles" :key="t.id" type="button" role="menuitemradio" :aria-checked="subtitle === t.id" @click="chooseSubtitle(t.id)">{{ t.label }}</button>
            <p v-if="!play?.subtitles.length" class="faint none">No subtitles in this file</p>
          </div>
        </div>
        <div v-if="(play?.audio.length || 0) > 1" class="menu-wrap">
          <button class="pill" type="button" :aria-expanded="menu === 'audio'" @click="menu = menu === 'audio' ? '' : 'audio'">Audio</button>
          <div v-if="menu === 'audio'" class="menu" role="menu">
            <button v-for="a in play?.audio" :key="a.index" type="button" role="menuitemradio" :aria-checked="play?.audioIndex === a.index" @click="chooseAudio(a.index)">{{ a.label }}</button>
          </div>
        </div>
        <button v-if="play?.next" class="ctl" type="button" aria-label="Next episode" @click="goNext">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5 5v14l10-7zM17 5h2v14h-2z" /></svg>
        </button>
        <button class="ctl" type="button" aria-label="Picture in picture" @click="pip">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2" /><rect x="12" y="11" width="7" height="6" rx="1" fill="currentColor" /></svg>
        </button>
        <button class="ctl" type="button" :aria-label="fullscreen ? 'Exit full screen' : 'Full screen'" @click="toggleFullscreen">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" /></svg>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.player { position: fixed; inset: 0; background: #000; color: var(--ink); overflow: hidden; }
.player.idle { cursor: none; }
.video { width: 100%; height: 100%; object-fit: contain; background: #000; }
.video::cue { font-family: var(--sans); font-size: clamp(18px, 2.6vw, 30px); background: rgba(0, 0, 0, 0.55); }
.top, .bottom { position: absolute; left: 0; right: 0; transition: opacity 0.25s; }
.hidden { opacity: 0; pointer-events: none; }
.top { top: 0; padding: 20px 24px 60px; display: flex; align-items: center; gap: 14px; background: linear-gradient(to bottom, rgba(0, 0, 0, 0.6), transparent); }
.titles { display: flex; flex-direction: column; }
.t1 { font-weight: 700; font-size: 17px; }
.t2 { color: var(--soft); font-size: 13px; }
.round { width: 44px; height: 44px; border-radius: 22px; border: 0; background: rgba(20, 19, 18, 0.6); display: flex; align-items: center; justify-content: center; }
.bottom { bottom: 0; padding: 60px 24px 18px; background: linear-gradient(to top, rgba(0, 0, 0, 0.75), transparent); display: flex; flex-direction: column; gap: 10px; }
.scrub { position: relative; height: 22px; display: flex; align-items: center; cursor: pointer; touch-action: none; }
.track { position: relative; width: 100%; height: 4px; border-radius: 2px; background: rgba(236, 232, 225, 0.25); }
.scrub:hover .track { height: 6px; }
.buf, .done { position: absolute; left: 0; top: 0; bottom: 0; border-radius: 2px; }
.buf { background: rgba(236, 232, 225, 0.35); }
.done { background: var(--accent); }
.tip { position: absolute; bottom: 24px; transform: translateX(-50%); background: rgba(20, 19, 18, 0.9); padding: 3px 8px; border-radius: 6px; font-size: 12.5px; font-variant-numeric: tabular-nums; }
.controls { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.ctl { width: 42px; height: 42px; border-radius: 21px; border: 0; background: transparent; display: flex; align-items: center; justify-content: center; }
.ctl:hover { background: rgba(255, 255, 255, 0.08); }
.time { font-variant-numeric: tabular-nums; margin-left: 6px; font-weight: 600; }
.mode { font-size: 12.5px; margin-left: 12px; }
.spacer { flex: 1; }
.vol { width: 90px; accent-color: var(--ink); }
.pill { height: 36px; padding: 0 12px; border-radius: 10px; border: 1px solid var(--line); background: rgba(28, 27, 25, 0.85); font-size: 13px; }
.menu-wrap { position: relative; }
.menu { position: absolute; right: 0; bottom: 44px; min-width: 200px; background: var(--raise); border: 1px solid var(--line); border-radius: 12px; padding: 6px; display: flex; flex-direction: column; }
.menu button { text-align: left; border: 0; background: transparent; padding: 10px 12px; border-radius: 8px; }
.menu button:hover { background: var(--raise-2); }
.menu button[aria-checked='true'] { font-weight: 700; color: var(--accent); }
.none { padding: 10px 12px; font-size: 13px; }
.spinner { position: absolute; left: 50%; top: 50%; width: 48px; height: 48px; margin: -24px; border-radius: 50%; border: 3px solid rgba(255, 255, 255, 0.2); border-top-color: var(--ink); animation: spin 0.9s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
.error-box { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); background: var(--raise); border: 1px solid var(--line); border-radius: 14px; padding: 22px; max-width: 420px; display: flex; flex-direction: column; gap: 14px; }
.row-actions { display: flex; gap: 8px; }
.next-card { position: absolute; right: 24px; bottom: 120px; background: rgba(28, 27, 25, 0.95); border: 1px solid var(--line); border-radius: 14px; padding: 16px; display: flex; flex-direction: column; gap: 8px; max-width: 320px; }
.small { font-size: 13px; }
@media (max-width: 720px) {
  .mode, .vol { display: none; }
  .bottom { padding: 40px 12px 12px; }
}
</style>
