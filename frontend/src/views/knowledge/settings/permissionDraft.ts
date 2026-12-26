import type { PolicyMember, PermissionRule } from '@/api/knowledge-base/permissions'

// Wire values in internal/application/access/kb_policy.go. Only the server
// decides a member's allowed rights and the current effective grants.
export const ASK = 1, READ = 2, DOWNLOAD = 4, EDIT = 8, MANAGE = 16
export const rights = [
  { key: 'ask', value: ASK, icon: 'chat' },
  { key: 'read', value: READ, icon: 'book-open' },
  { key: 'download', value: DOWNLOAD, icon: 'download' },
  { key: 'edit', value: EDIT, icon: 'edit' },
  { key: 'manage', value: MANAGE, icon: 'secured' },
] as const

export function toggleRight(mask: number, flag: number) {
  const next = mask ^ flag
  if (flag === READ && !(next & READ)) return next & ~(DOWNLOAD | EDIT)
  if ((flag === DOWNLOAD || flag === EDIT) && next & flag) return next | READ
  return next
}

export function draftRights(rule: PermissionRule, defaults: number, member?: PolicyMember) {
  if (!member) return rule.rights
  if (rule.mode === 'deny') return 0
  return (rule.mode === 'inherit' ? defaults : rule.rights) & member.allowed
}

export function affectedMembers(members: PolicyMember[], defaults: number) {
  return members.filter(m => m.rule.mode === 'inherit' && (defaults & m.allowed) !== m.effective)
}

// Missing on legacy KBs. A numeric zero is a deliberate denial.
export function documentActions(mask?: number) {
  if (typeof mask !== 'number') return undefined
  const read = Boolean(mask & READ)
  const download = read && Boolean(mask & DOWNLOAD)
  const edit = read && Boolean(mask & EDIT)
  return { read, download, edit, move: edit && download, manage: Boolean(mask & MANAGE) }
}
