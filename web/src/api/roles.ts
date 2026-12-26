import type { Schemas } from './client'

export const permissionsPath = '/rest/gidora/1/role/{id}/permissions'
export type RoleDetails = Omit<Schemas['RoleDetails'], 'self'>
