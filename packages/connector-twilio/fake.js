export { events, headers } from './events.js'

const ACCOUNT = 'AC0123456789abcdef0123456789abcdef'
const SERVICE = 'MG0123456789abcdef0123456789abcdef'
const base = `/2010-04-01/Accounts/${ACCOUNT}/Messages`

const message = (fields) => ({
  account_sid: ACCOUNT,
  api_version: '2010-04-01',
  date_updated: 'Tue, 17 Nov 2026 09:00:05 +0000',
  error_code: null,
  error_message: null,
  messaging_service_sid: null,
  num_media: '0',
  num_segments: '1',
  price: null,
  price_unit: 'USD',
  uri: `${base}/${fields.sid}.json`,
  subresource_uris: { media: `${base}/${fields.sid}/Media.json` },
  ...fields,
})

const messages = [
  message({
    sid: 'SM1342fe1b2c904d1ab04f0fc7a58abca9',
    direction: 'inbound',
    from: '+14017122661',
    to: '+15558675310',
    body: 'Is my order on its way?',
    status: 'received',
    date_created: 'Tue, 17 Nov 2026 08:58:00 +0000',
    date_sent: 'Tue, 17 Nov 2026 08:58:00 +0000',
  }),
  message({
    sid: 'SMded05904ccb347238880ca9264e8fe1c',
    direction: 'outbound-api',
    from: '+15558675310',
    to: '+14017122661',
    body: 'Your order left the warehouse this morning.',
    status: 'delivered',
    messaging_service_sid: SERVICE,
    price: '-0.00790',
    date_created: 'Mon, 16 Nov 2026 15:20:00 +0000',
    date_sent: 'Mon, 16 Nov 2026 15:20:02 +0000',
  }),
]

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const day = (sent) => new Date(sent).toISOString().slice(0, 10)

const matches = (input) => (one) =>
  (input.To === undefined || one.to === input.To) &&
  (input.From === undefined || one.from === input.From) &&
  (input.DateSent === undefined || day(one.date_sent) === input.DateSent)

export default {
  'send-sms': (input = {}) => {
    ensure(
      typeof input.To === 'string' && typeof input.From === 'string',
      "400 Bad Request: 21604 A 'To' and a 'From' phone number are required.",
    )
    ensure(
      typeof input.Body === 'string' && input.Body.length > 0,
      '400 Bad Request: 21602 Message body is required.',
    )
    return message({
      sid: 'SMfake00000000000000000000000000a1',
      direction: 'outbound-api',
      from: input.From,
      to: input.To,
      body: input.Body,
      status: 'queued',
      date_created: 'Tue, 17 Nov 2026 09:00:00 +0000',
      date_sent: null,
    })
  },
  'get-message': (input = {}) => {
    const sid = input.Sid ?? messages[0].sid
    const found = messages.find((one) => one.sid === sid)
    ensure(found !== undefined, `404 Not Found: 20404 The requested resource ${sid} was not found`)
    return found
  },
  'list-messages': (input = {}) => {
    const size = input.PageSize ?? 50
    const listed = messages.filter(matches(input)).slice(0, size)
    return {
      messages: listed,
      page: 0,
      page_size: size,
      start: 0,
      end: Math.max(listed.length - 1, 0),
      uri: `${base}.json?PageSize=${size}&Page=0`,
      first_page_uri: `${base}.json?PageSize=${size}&Page=0`,
      next_page_uri: null,
      previous_page_uri: null,
    }
  },
}
