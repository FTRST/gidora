/** Why there is nothing to show. `unset` waits for settings, `later` for a version that knows this gadget. */
export type Problem = 'missing' | 'refused' | 'slow' | 'failed' | 'unset' | 'later'
  | 'board' | 'sprint' | 'active' | 'closed' | 'noWork' | 'noIssues' | 'noChanges' | 'emptySprint' | 'notStarted' | 'unknown' | 'tooLong'

export class Stop extends Error {
  readonly why: Problem
  constructor(why: Problem) {
    super(why)
    this.why = why
  }
}
/** What a refused request says about the filter or the query. */
export function check<T>({ data, response }: { data?: T; response: Response }, missing: Problem = 'missing'): T {
  if (data !== undefined) return data
  throw new Stop(response.status === 404 ? missing : response.status === 400 ? 'refused' : response.status === 503 ? 'slow' : 'failed')
}
