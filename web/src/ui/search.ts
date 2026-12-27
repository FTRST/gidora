import type { InjectionKey, Ref } from 'vue'

export type Choice = { value: string; label: string; disabled?: boolean; name?: string }
export type Search = (text: string, signal: AbortSignal) => Promise<{ options: Choice[]; more?: boolean }>

// Dialogs can stay mounted after closing. Discard unfinished searches on close.
export const dialogSearch: InjectionKey<{ open: Ref<boolean>; pending: Set<string> }> = Symbol('dialogSearch')
