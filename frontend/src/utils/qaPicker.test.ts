import assert from 'node:assert/strict'
import test from 'node:test'
import { qaPickerRows } from './qaPicker.ts'
import { buildReferenceList, resolveReferenceSource } from './referenceSources.ts'

test('chat choices never add a read-only KB or expose an administration row', () => {
  const readable = { id: 'both', name: 'Both', document_rights: 3, knowledge_count: 5 }
  const rows = [
    { id: 'read', name: 'Read', document_rights: 2 },
    { id: 'manage', name: 'Manage', document_rights: 17, creator_id: 'hidden' },
    readable,
  ]
  assert.deepEqual(qaPickerRows(rows, [
    { id: 'ask', name: 'Ask' }, { id: 'manage', name: 'Manage' }, { id: 'both', name: 'Both' },
  ]), [
    { id: 'ask', name: 'Ask', askOnly: true }, { id: 'manage', name: 'Manage', askOnly: true }, readable,
  ])
  assert.deepEqual(qaPickerRows(rows, []), [])
  assert.equal(qaPickerRows(rows), rows)
})

test('numbered references stay separate and never generate navigation targets', () => {
  const refs = buildReferenceList([
    { restricted: true, seq: 1 },
    { knowledge_id: 'doc', knowledge_title: 'Visible', content: 'Allowed' },
    { restricted: true, seq: 3, knowledge_id: 'hidden', knowledge_title: 'Hidden', content: 'Hidden' },
  ])
  assert.deepEqual(refs.map(item => item.title), ['[1]', 'Visible', '[3]'])
  assert.equal(refs[1].knowledgeId, 'doc')
  for (const item of [refs[0], refs[2]]) {
    assert.equal(item.restricted, true)
    assert.equal(item.knowledgeId, undefined)
    assert.equal(item.chunkId, undefined)
    assert.equal(item.content, undefined)
  }
})

test('a text-only hit opens its passage without opening the original file', () => {
  const ref = { id: 'one', knowledge_id: 'doc', text_only: true, content: 'Parsed text' }
  const target = resolveReferenceSource([ref], { chunkId: 'one' })
  assert.equal(target?.textOnly, true)
  assert.equal(target?.content, ref.content)
  assert.equal(buildReferenceList([ref])[0].textOnly, true)
})
