import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { PolicyMember } from '@/api/knowledge-base/permissions'
import { ASK, READ, DOWNLOAD, EDIT, MANAGE, documentActions, toggleRight, draftRights, affectedMembers } from './permissionDraft.ts'

test('下载和编辑可分别开通，取消查阅同时关闭两项', () => {
  assert.equal(toggleRight(ASK, DOWNLOAD), ASK | READ | DOWNLOAD)
  assert.equal(toggleRight(0, EDIT), READ | EDIT)
  assert.equal(toggleRight(READ | DOWNLOAD, DOWNLOAD), READ)
  assert.equal(toggleRight(READ | DOWNLOAD | EDIT | MANAGE, READ), MANAGE)
})

const viewer: PolicyMember = {
  id: '1', name: '林晓', self: false, role: 'viewer', allowed: ASK | READ,
  effective: ASK, rule: { mode: 'inherit', rights: 0 },
}

test('继承按接口返回的上限收窄，个人例外整体替代默认权限', () => {
  assert.equal(draftRights(viewer.rule, READ | DOWNLOAD, viewer), READ)
  assert.equal(draftRights({mode: 'fixed', rights: ASK}, READ, viewer), ASK)
  assert.equal(draftRights({mode: 'deny', rights: 0}, ASK, viewer), 0)
})

test('修改默认权限只统计实际受影响的继承成员', () => {
  const blocked: PolicyMember = { ...viewer, id: '2', rule: { mode: 'deny', rights: 0 }, effective: 0 }
  const fixed: PolicyMember = { ...viewer, id: '3', rule: { mode: 'fixed', rights: ASK } }
  assert.deepEqual(affectedMembers([viewer, blocked, fixed], READ), [viewer])
  assert.deepEqual(affectedMembers([viewer, blocked, fixed], ASK), [])
})

test('文档操作按生效权限显示，管理、下载和编辑互不替代', () => {
  assert.equal(documentActions(undefined), undefined)
  for (const mask of [0, ASK]) assert.deepEqual(documentActions(mask), {read:false, download:false, edit:false, move:false, manage:false})
  assert.deepEqual(documentActions(MANAGE), {read:false, download:false, edit:false, move:false, manage:true})
  assert.deepEqual(documentActions(READ), {read:true, download:false, edit:false, move:false, manage:false})
  assert.deepEqual(documentActions(READ | DOWNLOAD), {read:true, download:true, edit:false, move:false, manage:false})
  assert.deepEqual(documentActions(READ | EDIT), {read:true, download:false, edit:true, move:false, manage:false})
  assert.equal(documentActions(READ | DOWNLOAD | EDIT)?.move, true)
})
