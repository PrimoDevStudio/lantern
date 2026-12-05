import type { Profile } from './useApi'

export function useMe() {
  const me = useState<Profile | null>('me', () => null)
  async function load() {
    if (!me.value) me.value = await useApi().get<Profile>('/api/me')
    return me.value
  }
  return { me, load }
}
