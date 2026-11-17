const at = '2026-11-17T09:00:00'

const order = (fields) => ({
  id: 727,
  number: '727',
  status: 'processing',
  currency: 'EUR',
  total: '29.35',
  customer_id: 25,
  date_created: at,
  date_modified: at,
  date_modified_gmt: '2026-11-17T08:00:00',
  ...fields,
})

export const events = {
  'order.created': order(),
  'order.updated': order({ status: 'completed', date_modified: '2026-11-17T09:30:00' }),
  'customer.created': {
    id: 25,
    email: 'robin.example@example.com',
    date_created: at,
    date_modified: at,
  },
}

export const headers = {
  'X-WC-Webhook-Source': 'https://shop.example.com/',
  'X-WC-Webhook-Topic': 'order.created',
  'X-WC-Webhook-Resource': 'order',
  'X-WC-Webhook-Event': 'created',
  'X-WC-Webhook-ID': '31',
  'X-WC-Webhook-Delivery-ID': '0f5c2b9a1d7e4c3b8a6f2e1d0c9b8a7f',
}
