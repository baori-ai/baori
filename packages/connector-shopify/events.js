const at = '2026-11-17T09:00:00-05:00'

const order = (id, fields) => ({
  id,
  admin_graphql_api_id: `gid://shopify/Order/${String(id)}`,
  name: '#1001',
  created_at: at,
  updated_at: at,
  financial_status: 'paid',
  fulfillment_status: null,
  ...fields,
})

export const events = {
  'orders/create': order(5101),
  'orders/updated': order(5101, { fulfillment_status: 'fulfilled' }),
  'customers/create': {
    id: 7201,
    admin_graphql_api_id: 'gid://shopify/Customer/7201',
    email: 'robin.example@example.com',
    created_at: at,
    updated_at: at,
  },
}

export const headers = {
  'X-Shopify-Topic': 'orders/create',
  'X-Shopify-Webhook-Id': 'b54557e4-bdd9-4b37-8a5f-bf7d70bcd043',
  'X-Shopify-Triggered-At': '2026-11-17T14:00:00.000Z',
  'X-Shopify-Shop-Domain': 'example-shop.myshopify.com',
}
