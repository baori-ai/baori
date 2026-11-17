const euros = (value) => ({ currency: 'EUR', value })

const payments = [
  {
    resource: 'payment',
    id: 'tr_7UhSN1zuXS',
    mode: 'test',
    status: 'paid',
    description: 'Order 12345',
    amount: euros('49.95'),
    amountRefunded: euros('10.00'),
    amountRemaining: euros('39.95'),
    method: 'ideal',
    metadata: { order_id: '12345' },
    sequenceType: 'oneoff',
    profileId: 'pfl_QkEhN94Ba',
    customerId: 'cst_8wmqcHMN4U',
    isCancelable: false,
    locale: 'nl_NL',
    countryCode: 'NL',
    redirectUrl: 'https://shop.example.com/order/12345',
    webhookUrl: 'https://agents.example.com/webhooks/mollie-payments',
    details: { consumerName: 'Robin Example', consumerAccount: 'NL55INGB0000000000' },
    createdAt: '2026-11-02T09:00:00+00:00',
    paidAt: '2026-11-02T09:01:30+00:00',
  },
  {
    resource: 'payment',
    id: 'tr_4qqhO89gsT',
    mode: 'test',
    status: 'open',
    description: 'Order 12346',
    amount: euros('15.00'),
    method: null,
    metadata: null,
    sequenceType: 'oneoff',
    profileId: 'pfl_QkEhN94Ba',
    customerId: null,
    isCancelable: false,
    redirectUrl: 'https://shop.example.com/order/12346',
    webhookUrl: null,
    details: null,
    createdAt: '2026-11-01T15:20:00+00:00',
    expiresAt: '2026-11-01T15:35:00+00:00',
  },
]

const customers = [
  {
    resource: 'customer',
    id: 'cst_8wmqcHMN4U',
    mode: 'test',
    name: 'Robin Example',
    email: 'robin.example@example.com',
    locale: 'nl_NL',
    metadata: null,
    createdAt: '2026-10-30T12:00:00+00:00',
  },
]

const refunds = [
  {
    resource: 'refund',
    id: 're_4qqhO89gsT',
    mode: 'test',
    description: 'One mug arrived broken',
    amount: euros('10.00'),
    status: 'refunded',
    paymentId: 'tr_7UhSN1zuXS',
    metadata: null,
    createdAt: '2026-11-03T10:00:00+00:00',
  },
]

export const notice = 'id=tr_7UhSN1zuXS'

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const paymentOf = (id = payments[0].id) => {
  const found = payments.find((one) => one.id === id)
  ensure(found !== undefined, `404 Not Found: No payment exists with token ${id}.`)
  return found
}

const page = (name, items) => ({ count: items.length, _embedded: { [name]: items } })

const cents = (value) => Math.round(Number(value) * 100)

export default {
  'get-payment': (input = {}) => paymentOf(input.id),
  'list-payments': (input = {}) => {
    const sorted = input.sort === 'asc' ? [...payments].reverse() : payments
    const start = input.from === undefined ? 0 : sorted.findIndex(({ id }) => id === input.from)
    return page('payments', start < 0 ? [] : sorted.slice(start, start + (input.limit ?? 50)))
  },
  'list-refunds': (input = {}) => {
    const payment = paymentOf(input.paymentId)
    return page(
      'refunds',
      refunds.filter(({ paymentId }) => paymentId === payment.id),
    )
  },
  'create-refund': (input = {}) => {
    const payment = paymentOf(input.paymentId)
    const amount = input.amount ?? euros('0.00')
    const left = payment.amountRemaining
    ensure(
      payment.status === 'paid' && left !== undefined,
      '422 Unprocessable Entity: The payment cannot be refunded.',
    )
    ensure(
      amount.currency === left.currency &&
        cents(amount.value) > 0 &&
        cents(amount.value) <= cents(left.value),
      '422 Unprocessable Entity: The amount is higher than the amount that remains on the payment.',
    )
    return {
      resource: 'refund',
      id: 're_fake1',
      mode: payment.mode,
      description: input.description ?? '',
      amount,
      status: 'queued',
      paymentId: payment.id,
      metadata: null,
      createdAt: '2026-11-17T09:00:00+00:00',
    }
  },
  'get-customer': (input = {}) => {
    const id = input.id ?? customers[0].id
    const found = customers.find((one) => one.id === id)
    ensure(found !== undefined, `404 Not Found: No customer exists with token ${id}.`)
    return found
  },
}
