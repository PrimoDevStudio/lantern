export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message) }
}

async function request<T>(method: string, path: string, body?: unknown, opts: { auth?: boolean } = {}): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 401 && opts.auth !== false) {
    await navigateTo('/profiles')
    throw new ApiError(401, 'Choose a profile first.')
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: any
  try { data = text ? JSON.parse(text) : undefined } catch { data = undefined }
  if (!res.ok) throw new ApiError(res.status, data?.error || res.statusText)
  return data as T
}

export function useApi() {
  return {
    get: <T>(p: string, opts?: { auth?: boolean }) => request<T>('GET', p, undefined, opts),
    post: <T>(p: string, b?: unknown, opts?: { auth?: boolean }) => request<T>('POST', p, b ?? {}, opts),
    put: <T>(p: string, b: unknown) => request<T>('PUT', p, b),
    del: (p: string) => request<void>('DELETE', p),
  }
}

export interface Progress { position: number; duration: number; completed: boolean; plays: number; updatedAt: string }

export interface Probe {
  container: string
  duration: number
  videoCodec: string
  width: number
  height: number
  hdr?: boolean
  audio: { index: number; codec: string; language: string; channels: number }[]
  subtitles: { index: number; codec: string; language: string }[]
}

export interface Item {
  id: number
  kind: 'film' | 'episode'
  seriesId?: number
  seriesTitle?: string
  title: string
  year?: number
  season?: number
  episode?: number
  episodeTitle?: string
  overview?: string
  size: number
  probe: Probe
  art?: { thumb?: string; poster?: string; backdrop?: string }
  addedAt: string
  progress?: Progress
}

export interface Series {
  id: number
  title: string
  year?: number
  overview?: string
  seasons: number
  episodes: number
  watched: number
  newEpisodes?: number
  lastAddedAt: number
  art?: { poster?: string; backdrop?: string }
}

export interface Next { item: Item; reason: 'continue' | 'next' | 'new-season' }

export interface Profile {
  id: number
  name: string
  color: string
  hasPin: boolean
  admin?: boolean
  prefs?: { subtitleLang: string; subtitlesOn: boolean; audioLang: string; maxBitrate: number }
}
