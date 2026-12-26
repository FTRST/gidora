import type { Schemas } from '../api/client'

/** The keys of deleted projects that keep something from being deleted, if that is the problem. */
export const trashed = (problem: unknown) => (problem as Schemas['ErrorCollection'] | undefined)?.errors?.trash ?? ''
