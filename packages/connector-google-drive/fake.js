const markdown = 'text/markdown'

const files = {
  'file-sizes': {
    name: 'sizes.md',
    mimeType: markdown,
    text: '# Sizes\n\n## Wide feet\n\nOrder half a size up for wide feet.\n',
  },
  'file-old-returns': { name: 'returns-2024', mimeType: markdown, trashed: true, text: '' },
  'file-returns': {
    name: 'Returns',
    mimeType: 'application/vnd.google-apps.document',
    text: '# Returns\n\nWorn shoes come back within thirty days, with the receipt.\n',
  },
  'file-stock': {
    name: 'Stock',
    mimeType: 'application/vnd.google-apps.spreadsheet',
    text: 'size,eu\n9,43\n10,44\n',
  },
  'file-receipt': { name: 'receipt.pdf', mimeType: 'application/pdf', text: '%PDF-1.7' },
}

const pages = [
  ['file-sizes', 'file-old-returns', 'file-returns'],
  ['file-stock', 'file-receipt'],
]

const listed = (id) => {
  const { name, mimeType, trashed = false } = files[id]
  return { id, name, mimeType, trashed, modifiedTime: '2026-11-01T09:00:00.000Z', version: '7' }
}

const native = (mimeType) => mimeType.startsWith('application/vnd.google-apps.')

const kept = (wanted) =>
  Object.fromEntries(Object.entries(files).filter(([, file]) => native(file.mimeType) === wanted))

const downloads = kept(false)
const exports = kept(true)
const nothing = { text: '', mimeType: 'text/plain' }

/** The files whose text holds the words of a fullText contains query, as Drive's own search finds them. */
const searched = (q) => {
  const words = (/fullText contains '((?:[^'\\]|\\.)*)'/u.exec(q)?.[1] ?? '').replace(
    /\\(.)/gu,
    '$1',
  )
  return Object.keys(files).filter(
    (id) => !files[id].trashed && files[id].text.toLowerCase().includes(words.toLowerCase()),
  )
}

export default {
  'list-files': (input) =>
    typeof input?.q === 'string'
      ? { files: searched(input.q).map(listed) }
      : input?.pageToken === 'page-2'
        ? { files: pages[1].map(listed) }
        : { nextPageToken: 'page-2', files: pages[0].map(listed) },
  'download-file': (input) => {
    const file = downloads[input?.fileId] ?? nothing
    return { content: file.text, mediaType: file.mimeType }
  },
  'export-file': (input) => {
    const mediaType = typeof input?.mimeType === 'string' ? input.mimeType : 'text/plain'
    return { content: (exports[input?.fileId] ?? nothing).text, mediaType }
  },
}
