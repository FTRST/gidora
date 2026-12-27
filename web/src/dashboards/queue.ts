type Job = () => Promise<void>

/** Runs jobs, at most `most` at once. Whenever there is room, `pick` chooses from those
 * that wait. A job must not fail. */
export function createQueue(most: number, pick: (waiting: number[]) => number | undefined) {
  const waiting = new Map<number, Job>()
  let running = 0
  function next() {
    while (running < most && waiting.size) {
      const ids = [...waiting.keys()]
      const id = pick(ids) ?? ids[0]!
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
    clear: () => waiting.clear(),
  }
}
