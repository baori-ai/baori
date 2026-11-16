const textOf = (value) => (typeof value === 'string' && value !== '' ? value : undefined)

export default {
  'get-note': (input) => ({ id: textOf(input?.id) ?? 'note_1', text: 'A note.' }),
  'add-note': (input) => ({ id: 'note_2', text: textOf(input?.text) ?? 'A new note.' }),
}
