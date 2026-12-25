import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

/** Calls Gidora's API. Paths, parameters and results are typed by the contract. */
export const api = createClient<paths>({ baseUrl: globalThis.location?.origin })

/** The shapes in the API contract, for example Schemas['IssueBean']. */
export type Schemas = components['schemas']
