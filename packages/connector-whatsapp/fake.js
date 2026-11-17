export { events, headers } from './events.js'

const PHONE_NUMBER_ID = '106540352242922'
const SENT = 'wamid.HBgLMTY1MDU1NTEyMzQVAgARGBJGQUtFMDAwMDAwMDAwMDAwMDEA'

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const checkNumber = (input) => {
  ensure(
    input.phone_number_id === undefined || input.phone_number_id === PHONE_NUMBER_ID,
    '400 Bad Request: error 100, Unsupported post request. The phone number id does not exist.',
  )
}

const accepted = (input) => {
  checkNumber(input)
  ensure(
    typeof input.to === 'string' && /^[1-9][0-9]{6,14}$/u.test(input.to),
    '400 Bad Request: error 131009, Parameter value is not valid: to',
  )
  return {
    messaging_product: 'whatsapp',
    contacts: [{ input: input.to, wa_id: input.to }],
    messages: [{ id: SENT, message_status: 'accepted' }],
  }
}

export default {
  'send-text': (input = {}) => {
    ensure(
      typeof input.text?.body === 'string' && input.text.body.length > 0,
      '400 Bad Request: error 100, The parameter text[body] is required.',
    )
    return accepted(input)
  },
  'send-template': (input = {}) => {
    ensure(
      typeof input.template?.name === 'string' && typeof input.template.language?.code === 'string',
      '400 Bad Request: error 132001, Template name does not exist in the translation',
    )
    return accepted(input)
  },
  'mark-read': (input = {}) => {
    checkNumber(input)
    ensure(
      typeof input.message_id === 'string' && input.message_id.startsWith('wamid.'),
      '400 Bad Request: error 131009, Parameter value is not valid: message_id',
    )
    return { success: true }
  },
}
