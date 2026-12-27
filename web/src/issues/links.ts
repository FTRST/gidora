import type { Schemas } from '../api/client'

type Link = Schemas['IssueLinkEnd']

/** The kind that says that work has to wait. Administrators can rename it, so its ID counts. */
export const blocks = '1'
export const otherEnd = (link: Link) => (link.outwardIssue ?? link.inwardIssue)!
/** What a link says about the issue whose page shows it. */
export const linkText = ({ type, outwardIssue }: Link) => (outwardIssue ? type.outward : type.inward) ?? ''
/** The unfinished issues that this one waits for. */
export const openBlockers = (links: Link[] = []) => links
  .filter((l) => l.type.id === blocks && l.inwardIssue && l.inwardIssue.fields?.status?.statusCategory?.key !== 'done')
  .map((l) => l.inwardIssue!)
