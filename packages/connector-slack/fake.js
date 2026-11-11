const refused = (error) => ({ ok: false, error })

const textOf = (value) => (typeof value === 'string' && value !== '' ? value : undefined)

const unknownChannel = 'C0UNKNOWN'

function posted(input, thread) {
  const channel = textOf(input?.channel)
  if (channel === undefined || channel === unknownChannel) return refused('channel_not_found')
  if (textOf(input?.text) === undefined) return refused('no_text')
  if (thread && textOf(input?.thread_ts) === undefined) return refused('thread_not_found')
  return { ok: true, channel, ts: thread ? '1767225660.000200' : '1767225600.000100' }
}

export default {
  'post-message': (input) => posted(input, false),
  'reply-to-message': (input) => posted(input, true),
  'lookup-user': (input) => {
    const email = textOf(input?.email)
    if (email === undefined || email.startsWith('nobody@')) return refused('users_not_found')
    return {
      ok: true,
      user: {
        id: 'U0FAKE0001',
        name: 'example',
        real_name: 'An Example Person',
        is_bot: false,
        tz: null,
      },
    }
  },
  'lookup-channel': (input) => {
    const channel = textOf(input?.channel)
    if (channel === undefined || channel === unknownChannel) return refused('channel_not_found')
    return {
      ok: true,
      channel: { id: channel, name: 'general', is_private: false, is_archived: false },
    }
  },
}
