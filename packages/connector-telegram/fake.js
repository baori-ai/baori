export { events, headers } from './events.js'

const BOT = { id: 7000000001, is_bot: true, first_name: 'Shop Bot', username: 'baori_shop_bot' }
const CHATS = {
  1111111: { id: 1111111, type: 'private', first_name: 'Sheena', last_name: 'Nelson' },
  '-1001234567890': {
    id: -1001234567890,
    type: 'supergroup',
    title: 'Order help',
    username: 'orderhelp',
    is_forum: false,
    description: 'Questions about orders.',
  },
}
const NAMES = { '@orderhelp': '-1001234567890' }
const CHAT_ID = /^(-?[1-9][0-9]{0,15}|@[A-Za-z][A-Za-z0-9_]{4,31})$/u

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const chatOf = (chatId) => {
  ensure(
    typeof chatId === 'string' && CHAT_ID.test(chatId),
    '400 Bad Request: error_code 400, Bad Request: chat_id is empty',
  )
  const found = CHATS[NAMES[chatId] ?? chatId]
  ensure(found !== undefined, '400 Bad Request: error_code 400, Bad Request: chat not found')
  return found
}

export default {
  'send-message': (input = {}) => {
    const chat = chatOf(input.chat_id)
    ensure(
      typeof input.text === 'string' && input.text.length > 0 && input.text.length <= 4096,
      '400 Bad Request: error_code 400, Bad Request: message text is empty',
    )
    ensure(
      input.parse_mode === undefined || ['MarkdownV2', 'HTML'].includes(input.parse_mode),
      '400 Bad Request: error_code 400, Bad Request: unsupported parse_mode',
    )
    const { id, type, title, username, first_name, last_name } = chat
    return {
      ok: true,
      result: {
        message_id: 1366,
        date: 1763370120,
        chat: { id, type, title, username, first_name, last_name },
        from: BOT,
        text: input.text,
      },
    }
  },
  'get-chat': (input = {}) => ({ ok: true, result: chatOf(input.chat_id) }),
}
