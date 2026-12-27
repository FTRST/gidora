import type { components } from '../src/api/schema'
import { canWatch, seesIssue, type Doc, type MockIssue, type MockLink, type MockLinkType, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { can, refuseArchived } from './permissions.ts'
import type { Views } from './views.ts'

type Operations = 'linkIssues' | 'getIssueLink' | 'deleteIssueLink' | 'getIssueLinkTypes' | 'getIssueLinkType'
  | 'createIssueLinkType' | 'updateIssueLinkType' | 'deleteIssueLinkType' | 'getIssueLinkTypesInUse'
type Texts = { name?: string; inward?: string; outward?: string }

const same = (a?: string, b?: string) => a?.toLowerCase() === b?.toLowerCase()
/** The links whose issues this person both sees, by the name of their kind. */
export function visibleLinks(state: State) {
  const found = state.issueLinks.flatMap((link) => {
    const [source, destination] = [link.source, link.destination].map((id) => state.issues.find((i) => i.id === id && seesIssue(state, i)))
    return source && destination ? [{ id: link.id, type: state.linkTypes.find((t) => t.id === link.typeId)!, source, destination }] : []
  })
  return found.sort((a, b) => a.type.name.localeCompare(b.type.name) || Number(a.id) - Number(b.id))
}

const visibleKinds = (state: State) => state.admins.has(state.me) || state.projects.some((p) => canWatch(state, p.id, state.me))
  ? state.linkTypes.toSorted((a, b) => a.name.localeCompare(b.name)) : []
function kindOf(state: State, id?: string, name?: string) {
  const found = visibleKinds(state).find((t) => (id ? t.id === id : same(t.name, name)))
  if (!found) throw notFound('The kind of link')
  return found
}
// The published operations answer 404 for this too.
function admin(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(404, 'Only server administrators can manage kinds of links.')
}
function read(state: State, body: Texts, old?: MockLinkType) {
  const { name, inward, outward } = { ...old, ...body }
  const out = { name: name?.trim() ?? '', inward: inward?.trim() ?? '', outward: outward?.trim() ?? '' }
  const wrong = Object.entries(out).filter(([, text]) => !text || [...text].length > 60 || /[\r\n\0]/.test(text))
  if (wrong.length) throw new ApiError(400, '', Object.fromEntries(wrong.map(([key]) => [key, 'Use 1 to 60 characters on one line.'])))
  if (state.linkTypes.some((t) => t !== old && same(t.name, out.name))) throw new ApiError(404, '', { name: 'Another kind of link has this name.' })
  return out
}

export function linkHandlers(findIssue: (state: State, idOrKey: string) => MockIssue | undefined, comment: (state: State, issue: MockIssue, comment: { body?: unknown }) => void): Pick<Handlers, Operations> {
  function find(state: State, ref?: { id?: string; key?: string }) {
    const found = findIssue(state, String(ref?.id ?? ref?.key ?? ''))
    if (!found) throw notFound('The issue')
    return found
  }
  function linkOf(state: State, id?: string) {
    const found = visibleLinks(state).find((l) => l.id === id)
    if (!found) throw notFound('The link')
    return found
  }
  function mayLink(state: State, ...issues: MockIssue[]) {
    if (!issues.some((i) => can(state, 'LINK_ISSUES', i.projectId, state.me, i, true))) throw new ApiError(404, 'You don’t have permission to link these issues.')
  }
  function record(state: State, type: MockLinkType, source: MockIssue, destination: MockIssue, added: boolean) {
    const created = new Date().toISOString()
    for (const [issue, text, other] of [[source, type.outward, destination], [destination, type.inward, source]] as const) {
      const entry = `${text} ${other.key}`
      issue.changes.push({ id: String(state.nextId++), author: state.me, created, items: [{
        field: 'Link', linked: other.id, ...(added ? { from: '', to: entry, toId: other.key } : { from: entry, to: '', fromId: other.key }) }] })
      // Otherwise the new time would tell of a link to people who can't see it.
      if (source.projectId === destination.projectId && !source.level && !destination.level) issue.updated = created
    }
  }
  return {
    linkIssues: ({ state, body }) => {
      const source = find(state, body.inwardIssue), destination = find(state, body.outwardIssue)
      if (source === destination) throw new ApiError(400, 'An issue can\'t be linked to itself.')
      if (body.comment) mayLink(state, source)
      else mayLink(state, source, destination)
      for (const i of [source, destination]) refuseArchived(state, i.projectId, i)
      const type = kindOf(state, body.type?.id, body.type?.name)
      const is = (l: MockLink, a: MockIssue, b: MockIssue) => l.typeId === type.id && l.source === a.id && l.destination === b.id
      if (!state.issueLinks.some((l) => is(l, source, destination) || (same(type.inward, type.outward) && is(l, destination, source)))) {
        if ([source, destination].some((i) => visibleLinks(state).filter((l) => l.source === i || l.destination === i).length >= 200)) throw new ApiError(413, 'An issue can have at most 200 links.')
        state.issueLinks.push({ id: String(state.nextId++), typeId: type.id, source: source.id, destination: destination.id })
        record(state, type, source, destination, true)
      }
      if (body.comment) comment(state, source, body.comment as { body?: Doc })
      return undefined
    },
    getIssueLink: ({ state, view, params }) => {
      const { id, type, source, destination } = linkOf(state, params.linkId)
      return { id, self: `${view.api}/issueLink/${id}`, type: view.linkType(type), inwardIssue: view.linked(source), outwardIssue: view.linked(destination) }
    },
    deleteIssueLink: ({ state, params }) => {
      const { id, type, source, destination } = linkOf(state, params.linkId)
      mayLink(state, source, destination)
      for (const i of [source, destination]) refuseArchived(state, i.projectId, i)
      state.issueLinks = state.issueLinks.filter((l) => l.id !== id)
      record(state, type, source, destination, false)
      return undefined
    },
    getIssueLinkTypes: ({ state, view }) => ({ issueLinkTypes: visibleKinds(state).map(view.linkType) }),
    getIssueLinkType: ({ state, view, params }) => view.linkType(kindOf(state, params.issueLinkTypeId)),
    createIssueLinkType: ({ state, view, body }) => {
      admin(state)
      const created = { id: String(state.nextId++), ...read(state, body) }
      state.linkTypes.push(created)
      return view.linkType(created)
    },
    updateIssueLinkType: ({ state, view, params, body }) => {
      admin(state)
      const found = kindOf(state, params.issueLinkTypeId)
      return view.linkType(Object.assign(found, read(state, body, found)))
    },
    deleteIssueLinkType: ({ state, params }) => {
      admin(state)
      const { id } = kindOf(state, params.issueLinkTypeId)
      state.linkTypes = state.linkTypes.filter((t) => t.id !== id)
      state.issueLinks = state.issueLinks.filter((l) => l.typeId !== id)
      return undefined
    },
    getIssueLinkTypesInUse: ({ state }) => {
      if (!state.admins.has(state.me)) throw new ApiError(403, 'Only server administrators can manage kinds of links.')
      return visibleKinds(state).map((t) => ({ ...t, links: state.issueLinks.filter((l) => l.typeId === t.id).length }))
    },
  }
}

/** An issue's links, each with the other end. */
export function presentLinks(state: State, issue: MockIssue, view: Pick<Views, 'api' | 'linkType' | 'linked'>): components['schemas']['IssueLinkEnd'][] {
  return visibleLinks(state).filter((l) => l.source === issue || l.destination === issue).map(({ id, type, source, destination }) => ({
    id, self: `${view.api}/issueLink/${id}`, type: view.linkType(type),
    ...(source === issue ? { outwardIssue: view.linked(destination) } : { inwardIssue: view.linked(source) }),
  }))
}

/** The issues that linkedIssues() stands for, or nothing for an unknown description. */
export function linkedTo(state: State, issue: MockIssue, description?: string) {
  if (description !== undefined && !visibleKinds(state).some((t) => same(t.inward, description) || same(t.outward, description))) return undefined
  const fits = (text: string) => description === undefined || same(text, description)
  return new Set(visibleLinks(state).flatMap(({ type, source, destination }) => [
    ...(source === issue && fits(type.outward) ? [destination] : []), ...(destination === issue && fits(type.inward) ? [source] : []),
  ]))
}
