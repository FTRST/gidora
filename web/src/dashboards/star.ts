import { api, type Schemas } from '../api/client'

/** Adds or removes the reader's star. */
export async function star(d: Schemas['Dashboard']) {
  const params = { path: { id: d.id! } }
  const path = '/rest/gidora/1/dashboard/{id}/favourite'
  const { response } = d.isFavourite ? await api.DELETE(path, { params }) : await api.PUT(path, { params })
  if (!response.ok) throw new Error()
  return !d.isFavourite
}
