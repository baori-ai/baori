const refused = (input) => {
  if (typeof input?.id !== 'string') throw new Error('get-note needs an id')
  return input.id
}

export default {
  'get-note': (input) => ({ id: refused(input), body: 'A note.' }),
  'create-note': (input) => ({ id: 'note_1', body: String(input?.body) }),
}

export const events = { 'note.created': { id: 'n-1', noteId: 7, extra: true } }
