const event = (id, type, object) => ({
  id,
  object: 'event',
  type,
  created: 1793700000,
  livemode: false,
  data: { object },
})

export const events = {
  'checkout.session.completed': event('evt_fake_1', 'checkout.session.completed', {
    id: 'cs_fake_1',
    object: 'checkout.session',
    payment_status: 'paid',
  }),
  'payment_intent.succeeded': event('evt_fake_2', 'payment_intent.succeeded', {
    id: 'pi_fake_1',
    object: 'payment_intent',
    amount: 4200,
    currency: 'eur',
    status: 'succeeded',
  }),
  'invoice.paid': event('evt_fake_3', 'invoice.paid', {
    id: 'in_fake_1',
    object: 'invoice',
    status: 'paid',
  }),
  'invoice.payment_failed': event('evt_fake_4', 'invoice.payment_failed', {
    id: 'in_fake_2',
    object: 'invoice',
    status: 'open',
  }),
  'charge.refunded': event('evt_fake_5', 'charge.refunded', {
    id: 'ch_fake_1',
    object: 'charge',
    refunded: true,
  }),
  'customer.subscription.deleted': event('evt_fake_6', 'customer.subscription.deleted', {
    id: 'sub_fake_1',
    object: 'subscription',
    status: 'canceled',
  }),
}
