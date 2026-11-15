const ticket = (id, type, { detail = {}, event = {} } = {}) => ({
  id,
  type: `zen:event-type:${type}`,
  time: '2026-11-15T08:00:00Z',
  account_id: 10001,
  detail: { id: '35436', subject: 'My order has not arrived', status: 'OPEN', ...detail },
  event,
})

export const events = {
  'ticket.created': ticket('zen-evt-1', 'ticket.created'),
  'ticket.status_changed': ticket('zen-evt-2', 'ticket.status_changed', {
    detail: { status: 'PENDING' },
    event: { previous: 'OPEN', current: 'PENDING' },
  }),
  'ticket.comment_added': ticket('zen-evt-3', 'ticket.comment_added', {
    event: { comment: { id: '7001', body: 'Thanks, we are looking into it.', is_public: true } },
  }),
}
