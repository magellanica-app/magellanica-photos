import { api, type Album } from '../api/client'
import { useUsersStore } from '../stores/users'

// The albums photos can be added to: the user's own, then other users' albums
// that gave the right, named with their owner.
export async function addableAlbums(signal?: AbortSignal): Promise<Album[]> {
  const users = useUsersStore()
  const [own, shared] = await Promise.all([api.GET('/albums', { signal }), api.GET('/albums/shared', { signal }), users.load(signal)])
  const others = (shared.data ?? [])
    .filter((album) => album.canAdd)
    .map((album) => ({ ...album, name: `${album.name} · ${users.login(album.ownerId) ?? ''}` }))
  return [...(own.data ?? []), ...others]
}
