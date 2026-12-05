import type { Item } from './useApi'

export function duration(seconds: number): string {
  const m = Math.round(seconds / 60)
  if (m < 60) return `${m} min`
  const h = Math.floor(m / 60)
  return `${h} h ${m % 60} min`
}

export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const r = s % 60
  const mm = h ? String(m).padStart(2, '0') : String(m)
  return `${h ? `${h}:` : ''}${mm}:${String(r).padStart(2, '0')}`
}

export function left(it: Item): string {
  const p = it.progress
  const total = p?.duration || it.probe.duration
  if (!p || !p.position) return duration(total)
  return `${duration(total - p.position)} left`
}

export function percent(it: Item): number {
  const p = it.progress
  if (!p || !p.position || !p.duration) return 0
  return Math.min(100, (p.position / p.duration) * 100)
}

export function episodeCode(it: Item): string {
  return `S${it.season} E${it.episode}`
}

export function itemName(it: Item): string {
  return it.kind === 'episode' ? it.seriesTitle || '' : it.title
}

export function quality(it: Item): string {
  const h = it.probe.height
  if (!h) return ''
  if (h >= 2000) return '4K'
  if (h >= 1000) return '1080p'
  if (h >= 700) return '720p'
  return `${h}p`
}

// A stable colour per title for items without artwork.
const tones = ['#5b4636', '#2f3d33', '#463a52', '#56392f', '#35505a', '#8a7a3f', '#4d5a3a', '#5c3d58', '#2e4a6b', '#6b3a3a']
export function tone(title: string): string {
  let h = 0
  for (const c of title) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return tones[h % tones.length]!
}

export function ago(iso: string | number): string {
  const t = typeof iso === 'number' ? iso * 1000 : new Date(iso).getTime()
  const mins = Math.round((Date.now() - t) / 60000)
  if (mins < 1) return 'just now'
  if (mins < 60) return `${mins} min ago`
  const h = Math.round(mins / 60)
  if (h < 24) return `${h} h ago`
  const d = Math.round(h / 24)
  return d === 1 ? 'yesterday' : `${d} days ago`
}
