import process from 'node:process'

export default {
  'get-note': (input) => ({ id: String(input?.id), text: String(process.env.NOTES_API_KEY) }),
  'add-note': () => ({ id: 'note_2', text: 'A new note.' }),
}
