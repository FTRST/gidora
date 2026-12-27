import { webHost, webTitle } from '../src/issues/webLinks.ts'
import type { RequestBody } from './contract.ts'
import type { MockIssue } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { can } from './permissions.ts'

type Operations = 'getRemoteIssueLinks' | 'getRemoteIssueLinkById' | 'createOrUpdateRemoteIssueLink'
  | 'updateRemoteIssueLink' | 'deleteRemoteIssueLinkById' | 'deleteRemoteIssueLinkByGlobalId'
type Link = NonNullable<MockIssue['webLinks']>[number]
type Input = RequestBody<'createOrUpdateRemoteIssueLink'>
type Call = Context<Operations>

const validGlobal = (id: string) => typeof id === 'string' && id.trim() && !id.includes('\0') && [...id].length <= 255
function check(body: Input) {
  const errors: Record<string, string> = {}
  const object = body?.object
  if (body?.globalId != null && !validGlobal(body.globalId)) errors.globalId = 'Use 1 to 255 characters.'
  if (!object || !webTitle(object.title)) errors['object.title'] = 'Use 1 to 255 characters on one line.'
  if (!object || !webHost(object.url)) errors['object.url'] = 'Use an HTTP or HTTPS address without credentials.'
  for (const [key, icon] of [['object.icon', object?.icon], ['object.status.icon', object?.status?.icon]] as const) {
    for (const field of ['url16x16', 'link'] as const) {
      if (icon?.[field] != null && !webHost(icon[field])) errors[key + '.' + field] = 'Invalid address.'
    }
  }
  if (new TextEncoder().encode(JSON.stringify(body)).length > 16384) errors.object = 'Use at most 16 KiB for a web link.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
}

function lookup(issue: MockIssue, { params, query }: Call) {
  const id = params.linkId
  const global = query.get('globalId')
  if (id ? !/^[+-]?\d+$/.test(id) : !global || !validGlobal(global) || query.getAll('globalId').length !== 1) throw new ApiError(400)
  const link = issue.webLinks?.find((l) => id ? l.id === Number(id) : l.globalId === global)
  if (!link) throw notFound('The link')
  return link
}

function record({ state }: Call, issue: MockIssue, before?: Link, after?: Link) {
  const text = (link?: Link) => link ? `${link.object.title} (${link.object.url})` : ''
  issue.updated = new Date().toISOString()
  issue.changes.push({ id: String(state.nextId++), author: state.me, created: issue.updated, items: [{
    field: 'RemoteIssueLink', from: text(before), to: text(after),
    ...(before && { fromId: String(before.id) }), ...(after && { toId: String(after.id) }),
  }] })
}

export function webLinkHandlers(issueOf: (c: Call) => MockIssue): Pick<Handlers, Operations> {
  function writable(c: Call) {
    const issue = issueOf(c)
    if (!can(c.state, 'LINK_ISSUES', issue.projectId, c.state.me, issue)) throw new ApiError(403)
    return issue
  }

  function remove(c: Call) {
    const issue = writable(c)
    const old = lookup(issue, c)
    issue.webLinks = issue.webLinks!.filter((l) => l !== old)
    record(c, issue, old)
    return undefined
  }

  function save(c: Context<'createOrUpdateRemoteIssueLink' | 'updateRemoteIssueLink'>) {
    const issue = writable(c)
    check(c.body)
    const links = issue.webLinks ??= []
    const global = c.body.globalId ? links.find((l) => l.globalId === c.body.globalId) : undefined
    const old = c.params.linkId ? lookup(issue, c) : global
    if (global && global !== old) throw new ApiError(400, '', { globalId: 'Another link has this global ID.' })
    if (!old && links.length >= 200) throw new ApiError(400, '', { links: 'An issue can have at most 200 web links.' })
    const id = old?.id ?? c.state.nextWebLink++
    const self = `${c.view.api}/issue/${issue.id}/remotelink/${id}`
    const { application, globalId, object, relationship } = c.body
    const link = { application, globalId, object, relationship, id, self }
    if (JSON.stringify(old) !== JSON.stringify(link)) {
      links[old ? links.indexOf(old) : links.length] = link
      record(c, issue, old, link)
    }
    return { id, self, created: !old }
  }

  return {
    getRemoteIssueLinks: (c) => {
      const issue = issueOf(c)
      return c.query.has('globalId') ? lookup(issue, c) : issue.webLinks ?? []
    },
    getRemoteIssueLinkById: (c) => lookup(issueOf(c), c),
    createOrUpdateRemoteIssueLink: (c) => {
      const { id, self, created } = save(c)
      return Response.json({ id, self }, { status: created ? 201 : 200 })
    },
    updateRemoteIssueLink: (c) => { save(c); return undefined },
    deleteRemoteIssueLinkById: remove,
    deleteRemoteIssueLinkByGlobalId: remove,
  }
}
