import { tool } from 'baori'
import { Tool } from 'baori/testing'

/** The sample SharePoint library the handbook syncs on fakes: two policies, by their Graph item id. */
const library: Record<string, { name: string; text: string }> = {
  'item-leave': {
    name: 'leave-policy.md',
    text: '# Leave policy\n\n## Annual leave\n\nStaff get 25 days of paid leave a year, booked with their manager.\n',
  },
  'item-expenses': {
    name: 'expenses-policy.md',
    text: '# Expenses policy\n\n## Claims\n\nClaim travel and meals within 30 days, with the receipt.\n',
  },
}

const delta = 'https://graph.microsoft.com/v1.0/drives/drive-policies/root/delta?token=sample-1'

/** The first sync lists the whole library; a sync after it is given the kept token and finds nothing changed. */
Tool.fake(tool('sharepoint/list-changes'), (input: { token?: string }) => ({
  value:
    input.token === undefined
      ? Object.entries(library).map(([id, one]) => ({
          id,
          name: one.name,
          file: { mimeType: 'text/markdown' },
        }))
      : [],
  '@odata.deltaLink': delta,
}))

Tool.fake(tool('sharepoint/download-file'), (input: { item_id: string }) => ({
  content: library[input.item_id]?.text ?? '',
  mediaType: 'text/markdown',
}))
