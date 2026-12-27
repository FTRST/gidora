type Job = () => Promise<void>

/** Runs jobs, at most `most` at once. Whenever there is room, `pick` chooses from those
 * that wait. Return null to pause and undefined for the first. A job must not fail. */
export function createQueue(most: number, pick: (waiting: number[]) => number | undefined | null) {
  const waiting = new Map<number, Job>()
  let running = 0
  function next() {
    while (running < most && waiting.size) {
      const ids = [...waiting.keys()]
      const choice = pick(ids)
      if (choice === null) return // Nothing near the screen.
      const id = choice ?? ids[0]!
      const job = waiting.get(id)!
      waiting.delete(id)
      running++
      void job().finally(() => {
        running--
        next()
      })
    }
  }
  return {
    /** Adding an ID that still waits replaces its job. */
    add(jobs: [id: number, job: Job][]) {
      for (const [id, job] of jobs) waiting.set(id, job)
      next()
    },
    resume: next,
    clear: () => waiting.clear(),
  }
}

/** Share pending and successful answers only within this dashboard refresh. */
export function sharedReads() {
  const answers = new Map<string, Promise<unknown>>()
  return function read<T>(parts: unknown[], load: () => Promise<T>): Promise<T> {
    const key = JSON.stringify(parts)
    const previous = answers.get(key)
    if (previous) return previous as Promise<T>
    const answer = load()
    answers.set(key, answer)
    answer.catch(() => answers.delete(key))
    return answer
  }
}

export type Read = ReturnType<typeof sharedReads>
