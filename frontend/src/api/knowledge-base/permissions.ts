import { get, put } from '@/utils/request'

export type PersonalMode = 'inherit' | 'fixed' | 'deny'
export type PermissionRule = { mode: PersonalMode | 'default'; rights: number }
export interface PolicyMember {
  id: string
  name: string
  role: string
  self: boolean
  allowed: number
  effective: number
  rule: PermissionRule & { mode: PersonalMode }
}
export interface KBPolicy {
  revision: number
  defaults: number
  members: PolicyMember[]
  history: Array<{
    id: number
    created_at: string
    target_id: string
    details: { actor: string; member: string; before: PermissionRule; after: PermissionRule; affected?: string[] }
  }>
}

export function getKBPolicy(kbId: string) {
  return get<{ data: KBPolicy }>(`/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/permissions`)
}

export function saveKBPolicy(kbId: string, revision: number, subject: string, rule: PermissionRule) {
  return put(`/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/permissions`, { revision, subject, ...rule })
}
