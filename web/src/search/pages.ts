/** Reads a list to its end. */
export async function allPages<T>(read: (startAt: number) => Promise<{ data?: { values?: T[]; isLast?: boolean } }>) {
  const all: T[] = []
  for (;;) {
    const { data } = await read(all.length)
    if (!data?.values) throw new Error()
    all.push(...data.values)
    if (data.isLast || !data.values.length) return all
  }
}
