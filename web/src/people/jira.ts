import type { Schemas } from '../api/client'

export const cloudSite = (value: string) => /^https:\/\/[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.atlassian\.net$/i.test(value)

export function edits(people: Pick<Schemas['JiraPerson'], 'id' | 'email'>[]) {
  return Object.fromEntries(people.filter((p) => p.email.trim()).map((p) => [p.id, p.email.trim()]))
}

export const percent = (count: number, estimate: number) => estimate > 0 ? Math.min(90, Math.floor(10 * count / estimate) * 10) : 0

type Counts = Pick<Schemas['JiraProject'], 'issues' | 'files' | 'accounts'>
export function totals(projects: Counts[]) {
  return projects.reduce((a, p) => ({ issues: a.issues + p.issues, files: a.files + p.files, accounts: a.accounts + p.accounts }), { issues: 0, files: 0, accounts: 0 })
}
