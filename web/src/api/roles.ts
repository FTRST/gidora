import type { Schemas } from './client'

export const detailsPath = '/rest/gidora/1/role/{id}'
export type RoleDetails = Omit<Schemas['RoleDetails'], 'self'>
