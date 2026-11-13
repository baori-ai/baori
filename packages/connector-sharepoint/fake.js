const graph = 'https://graph.microsoft.com/v1.0/drives/drive-policies/root/delta'

const files = {
  'item-returns': {
    name: 'returns.md',
    mimeType: 'text/markdown',
    text: '# Returns\n\nWorn shoes come back within thirty days, with the receipt.\n',
  },
  'item-sizes': {
    name: 'sizes.txt',
    mimeType: 'text/plain',
    text: 'Order half a size up for wide feet.\n',
  },
  'item-contract': { name: 'supplier.pdf', mimeType: 'application/pdf', text: '%PDF-1.7' },
}

const listed = (id) => ({
  id,
  name: files[id].name,
  file: { mimeType: files[id].mimeType },
  lastModifiedDateTime: '2026-11-01T09:00:00Z',
  size: files[id].text.length,
})

const pages = {
  start: {
    value: [
      { id: 'item-root', name: 'root', folder: { childCount: 3 } },
      listed('item-returns'),
      { id: 'item-old-returns', deleted: { state: 'deleted' } },
    ],
    '@odata.nextLink': `${graph}?token=page-2`,
  },
  'page-2': {
    value: [listed('item-sizes'), listed('item-contract')],
    '@odata.deltaLink': `${graph}?token=delta-1`,
  },
  'delta-1': { value: [], '@odata.deltaLink': `${graph}?token=delta-1` },
}

const tokenOf = (marker) => String(marker ?? 'start').replace(/^.*token=/u, '')

const nothing = { text: '', mimeType: 'text/plain' }

export default {
  'list-changes': (input) => pages[tokenOf(input?.token)] ?? pages.start,
  'download-file': (input) => {
    const file = files[input?.item_id] ?? nothing
    return { content: file.text, mediaType: file.mimeType }
  },
}
