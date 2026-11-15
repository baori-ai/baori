const textOf = (value) => (typeof value === 'string' && value !== '' ? value : undefined)

export default {
  'reply-in-thread': (input) => {
    const thread = textOf(input?.conversationId) ?? '19:fake@thread.tacv2;messageid=1767225600000'
    const count = thread.length + (textOf(input?.text)?.length ?? 0)
    return { id: String(1767225660000 + count) }
  },
}
