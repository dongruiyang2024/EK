import { documentActions } from '../views/knowledge/settings/permissionDraft'

export type QAChoice = { id: string; name: string }

// A manager may have an administration row without document access.
// Join only to rows that the document browser can actually read.
export function qaPickerRows(rows: any[], choices?: QAChoice[]): any[] {
  if (!choices) return rows
  const readable = new Map(rows
    .filter(row => documentActions(row.document_rights)?.read !== false)
    .map(row => [row.id, row]))
  return choices.map(({ id, name }) => readable.get(id) ?? { id, name, askOnly: true })
}
