export { events } from './events.js'

const created = 1767225600

const idOf = (value, fallback) => (typeof value === 'string' && value !== '' ? value : fallback)

const amountOf = (value) => (Number.isInteger(value) && value > 0 ? value : 4200)

export default {
  'retrieve-customer': (input) => ({
    id: idOf(input?.customer, 'cus_fake1'),
    object: 'customer',
    email: 'person@example.com',
    name: 'An Example Person',
    description: null,
    currency: 'usd',
    balance: 0,
    delinquent: false,
    created,
    livemode: false,
  }),
  'retrieve-charge': (input) => ({
    id: idOf(input?.charge, 'ch_fake1'),
    object: 'charge',
    amount: 4200,
    amount_refunded: 0,
    currency: 'usd',
    customer: 'cus_fake1',
    description: 'An example charge',
    paid: true,
    refunded: false,
    status: 'succeeded',
    payment_intent: 'pi_fake1',
    receipt_email: 'person@example.com',
    created,
    livemode: false,
  }),
  'retrieve-payment-intent': (input) => ({
    id: idOf(input?.intent, 'pi_fake1'),
    object: 'payment_intent',
    amount: 4200,
    amount_received: 4200,
    currency: 'usd',
    customer: 'cus_fake1',
    description: 'An example payment',
    status: 'succeeded',
    latest_charge: 'ch_fake1',
    receipt_email: 'person@example.com',
    created,
    livemode: false,
  }),
  'create-refund': (input) => ({
    id: 're_fake1',
    object: 'refund',
    amount: amountOf(input?.amount),
    currency: 'usd',
    charge: idOf(input?.charge, 'ch_fake1'),
    payment_intent: idOf(input?.payment_intent, 'pi_fake1'),
    reason: idOf(input?.reason, 'requested_by_customer'),
    status: 'succeeded',
    created,
  }),
}
