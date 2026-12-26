import type { Schemas } from '../api/client'

export const securityPath = '/rest/api/3/issuesecurityschemes'
export const savePath = '/rest/gidora/1/security'
export type Security = Schemas['SecurityScheme'] & { id: number; version: number; members: Schemas['SecurityLevelMember'][] }
export type Level = Schemas['LevelChange'] & { name: string; description: string; isDefault: boolean; members: Schemas['PermissionHolder'][] }
