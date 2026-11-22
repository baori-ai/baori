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
  return {
    id,
    name,
    mimeType,
    trashed,
    modifiedTime: '2026-11-01T09:00:00.000Z',
    version: versionOf(id),
  }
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

const versions = new Map()
const versionOf = (id) => versions.get(id) ?? '7'
function createFile(input) {
  const id = `file-new-${Object.keys(files).length}`
  files[id] = {
    name: input?.name ?? 'untitled',
    mimeType: markdown,
    text: String(input?.body ?? ''),
  }
  versions.set(id, '1')
  return { id, name: files[id].name, version: '1' }
}

function updateFile(input) {
  const id = input?.fileId ?? 'file-unnamed'
  files[id] ??= { name: id, mimeType: markdown, text: '' }
  files[id].text = String(input?.body ?? '')
  const next = String(Number(versionOf(id)) + 1)
  versions.set(id, next)
  return { id, version: next }
}

export default {
  'create-file': createFile,
  'update-file': updateFile,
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
