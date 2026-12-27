// Reads the API contract and gives each operation its types.
import contract from '../../api/openapi.json' with { type: 'json' }
import type { operations } from '../src/api/schema'

export type OperationId = keyof operations
type Json<T> = T extends { content: { 'application/json': infer B } } ? B : undefined
type Responses<Id extends OperationId> = operations[Id]['responses']
type Success = 201 | 200 | 202 | 303
/** What a successful call returns, or undefined when there is no body. */
export type Reply<Id extends OperationId> = [Success & keyof Responses<Id>] extends [never] ? undefined : Json<Responses<Id>[Success & keyof Responses<Id>]>
export type RequestBody<Id extends OperationId> = Json<NonNullable<operations[Id]['requestBody']>>

export interface Operation {
  id: OperationId
  method: string
  path: string
  pattern: RegExp
  names: string[]
  status: number
}

const literal = (path: string) => path.replace(/[.*+?^$()|[\]\\]/g, '\\$&')

export const operationList: Operation[] = Object.entries(contract.paths)
  .flatMap(([path, methods]) =>
    Object.entries(methods as Record<string, { operationId: string; responses: Record<string, unknown> }>).map(([method, op]) => ({
      id: op.operationId as OperationId,
      method: method.toUpperCase(),
      path,
      pattern: new RegExp(`^${literal(path).replace(/\{\w+\}/g, '([^/]+)')}$`),
      names: [...path.matchAll(/\{(\w+)\}/g)].map((m) => m[1]!),
<<<<<<< HEAD
      status: [201, 202, 204, 200, 302, 303].find((s) => String(s) in op.responses)!,
=======
      status: [201, 204, 200, 302, 303, 202].find((s) => String(s) in op.responses)!,
>>>>>>> 5dc3608 (Mock priorities and priority schemes in the web)
    })),
  )
  // Fixed paths win over ones with parameters: /filter/my before /filter/{id}.
  .sort((a, b) => a.names.length - b.names.length)
