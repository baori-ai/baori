const conversation = { type: 'conversation', id: '215470', state: 'open' }
const contact = { type: 'contact', id: '6650a1b2c3d4e5f6a7b8c9d0', role: 'user' }

const notice = (id, topic, item) => ({
  type: 'notification_event',
  app_id: 'abc12345',
  id,
  topic,
  created_at: 1794700000,
  delivery_attempts: 1,
  first_sent_at: 1794700000,
  data: { type: 'notification_event_data', item },
})

export const events = {
  'conversation.user.created': notice('notif_001', 'conversation.user.created', conversation),
  'conversation.user.replied': notice('notif_002', 'conversation.user.replied', conversation),
  'conversation.admin.replied': notice('notif_003', 'conversation.admin.replied', conversation),
  'conversation.admin.noted': notice('notif_004', 'conversation.admin.noted', conversation),
  'contact.user.created': notice('notif_005', 'contact.user.created', contact),
}
