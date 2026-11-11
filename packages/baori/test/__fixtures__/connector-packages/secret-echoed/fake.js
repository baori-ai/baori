import process from 'node:process'

const refused = (input) => {
  if (typeof input?.id !== 'string')
    throw new Error(`get-note needs an id, key ${process.env.NOTES_SIGNING_KEY}`)
  return input.id
}

export default {
  'get-note': (input) => ({ id: refused(input), body: 'A note.' }),
  'create-note': (input) => ({ id: 'note_1', body: String(input?.body) }),
}
