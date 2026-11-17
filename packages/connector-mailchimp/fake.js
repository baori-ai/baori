const LIST = 'a6b5da1054'
const at = '2026-11-17T09:00:00+00:00'

const KNOWN = { 'robin.example@example.com': '52a049bc29ad102b1aa81cb43d668f62' }

const fold = (text, seed) => {
  let sum = (2166136261 ^ seed) >>> 0
  for (const char of text) sum = Math.imul(sum ^ char.charCodeAt(0), 16777619) >>> 0
  return sum.toString(16).padStart(8, '0')
}

const hashOf = (email) =>
  KNOWN[email.toLowerCase()] ?? [1, 2, 3, 4].map((seed) => fold(email.toLowerCase(), seed)).join('')

const lists = {
  [LIST]: {
    id: LIST,
    web_id: 205,
    name: 'Shop newsletter',
    permission_reminder: 'You signed up for news from the Example shop.',
    date_created: '2026-01-05T10:00:00+00:00',
    double_optin: true,
    stats: { member_count: 1, unsubscribe_count: 0, campaign_count: 2, last_sub_date: at },
  },
}

const memberOf = (email, fields) => ({
  id: hashOf(email),
  email_address: email,
  unique_email_id: 'f1e2d3c4b5',
  full_name: 'Robin Example',
  email_type: 'html',
  status: 'subscribed',
  merge_fields: { FNAME: 'Robin', LNAME: 'Example' },
  language: 'en',
  vip: false,
  last_changed: at,
  timestamp_signup: at,
  timestamp_opt: at,
  list_id: LIST,
  tags_count: 1,
  tags: [{ id: 501, name: 'customer' }],
  ...fields,
})

const members = new Map([
  [hashOf('robin.example@example.com'), memberOf('robin.example@example.com')],
])

const campaign = (id, status, fields) => ({
  id,
  type: 'regular',
  status,
  create_time: '2026-11-09T12:00:00+00:00',
  send_time: '',
  emails_sent: 0,
  content_type: 'template',
  recipients: { list_id: LIST, list_name: 'Shop newsletter', segment_text: '', recipient_count: 1 },
  report_summary: {
    opens: 0,
    unique_opens: 0,
    open_rate: 0,
    clicks: 0,
    subscriber_clicks: 0,
    click_rate: 0,
  },
  ...fields,
})

const sender = { from_name: 'Example shop', reply_to: 'hello@example.com' }

const campaigns = [
  campaign('42694e9e57', 'sent', {
    web_id: 9001,
    send_time: '2026-11-10T08:00:00+00:00',
    emails_sent: 1,
    settings: {
      subject_line: 'Our autumn mugs are here',
      preview_text: 'Three new colours.',
      title: 'Autumn mugs',
      ...sender,
    },
  }),
  campaign('5b7c1d2e3f', 'save', {
    web_id: 9002,
    settings: {
      subject_line: 'Winter opening hours',
      preview_text: '',
      title: 'Winter hours',
      ...sender,
    },
  }),
]

const notFound = () =>
  new Error('404 Resource Not Found: The requested resource could not be found.')

const listOf = (id) => {
  if (!Object.hasOwn(lists, String(id))) throw notFound()
  return lists[id]
}

const keyOf = (who) => {
  const text = String(who ?? '')
  return text.includes('@') ? hashOf(text) : text
}

const found = (input) => {
  listOf(input.list_id)
  const one = members.get(keyOf(input.subscriber_hash))
  if (one === undefined) throw notFound()
  return one
}

const statusOf = (input, held) =>
  held === undefined ? (input.status_if_new ?? 'pending') : (input.status ?? held.status)

function upsertMember(input) {
  listOf(input.list_id)
  const email = String(input.email_address ?? '')
  if (keyOf(input.subscriber_hash) !== hashOf(email)) {
    throw new Error(
      '400 Invalid Resource: The email address does not match the member in the address.',
    )
  }
  const held = members.get(hashOf(email)) ?? { tags: [], tags_count: 0, language: '' }
  const isNew = !members.has(hashOf(email))
  const next = memberOf(email, {
    ...held,
    status: statusOf(input, isNew ? undefined : held),
    merge_fields: { ...held.merge_fields, ...input.merge_fields },
    language: input.language ?? held.language,
    email_type: input.email_type ?? held.email_type ?? 'html',
  })
  members.set(next.id, next)
  return next
}

function tagMember(input) {
  const one = found(input)
  let tags = one.tags
  for (const { name, status } of input.tags ?? []) {
    tags = tags.filter((tag) => tag.name !== name)
    if (status === 'active') tags = [...tags, { id: 600 + tags.length, name }]
  }
  members.set(one.id, { ...one, tags, tags_count: tags.length })
  return {}
}

function listCampaigns(input = {}) {
  const matched = campaigns.filter(
    (one) =>
      (input.status === undefined || one.status === input.status) &&
      (input.list_id === undefined || one.recipients.list_id === input.list_id),
  )
  const start = Number(input.offset ?? 0)
  const page = matched.slice(start, start + Number(input.count ?? 10))
  return { campaigns: page, total_items: matched.length }
}

export default {
  'get-list': (input = {}) => listOf(input.list_id ?? LIST),
  'get-member': (input = {}) => found({ list_id: LIST, ...input }),
  'upsert-member': (input = {}) => upsertMember({ list_id: LIST, ...input }),
  'tag-member': (input = {}) => tagMember({ list_id: LIST, ...input }),
  'list-campaigns': listCampaigns,
}
