const chat = { id: 1111111, first_name: 'Sheena', last_name: 'Nelson', type: 'private' }
const from = {
  id: 1111111,
  is_bot: false,
  first_name: 'Sheena',
  last_name: 'Nelson',
  language_code: 'en',
}

export const events = {
  'message.received': {
    update_id: 10000,
    message: { message_id: 1365, date: 1763370000, chat, from, text: 'Is my order on its way?' },
  },
  'message.edited': {
    update_id: 10001,
    edited_message: {
      message_id: 1365,
      date: 1763370000,
      edit_date: 1763370060,
      chat,
      from,
      text: 'Is my order 1042 on its way?',
    },
  },
}

export const headers = {
  'Content-Type': 'application/json',
}
