export { events, headers } from './events.js'

const at = '2026-11-17T09:00:00Z'
const money = (amount) => ({ shopMoney: { amount, currencyCode: 'EUR' } })
const gid = (kind, id) => `gid://shopify/${kind}/${String(id)}`

const orders = [
  {
    id: gid('Order', 5101),
    name: '#1001',
    createdAt: at,
    updatedAt: at,
    cancelledAt: null,
    displayFinancialStatus: 'PAID',
    displayFulfillmentStatus: 'UNFULFILLED',
    note: 'Please leave at the back door.',
    tags: ['gift'],
    totalPriceSet: money('42.50'),
    lineItems: { nodes: [{ title: 'Example mug', quantity: 2, sku: 'MUG-1' }] },
  },
  {
    id: gid('Order', 5102),
    name: '#1002',
    createdAt: '2026-11-16T09:00:00Z',
    updatedAt: at,
    cancelledAt: null,
    displayFinancialStatus: 'REFUNDED',
    displayFulfillmentStatus: 'FULFILLED',
    note: null,
    tags: [],
    totalPriceSet: money('12.00'),
    lineItems: { nodes: [{ title: 'Example card', quantity: 1, sku: null }] },
  },
]

const customers = [
  {
    id: gid('Customer', 7201),
    displayName: 'Robin Example',
    firstName: 'Robin',
    lastName: 'Example',
    defaultEmailAddress: { emailAddress: 'robin.example@example.com' },
    defaultPhoneNumber: { phoneNumber: '+31600000000' },
    numberOfOrders: '2',
    amountSpent: { amount: '54.50', currencyCode: 'EUR' },
    tags: ['vip'],
    note: null,
    createdAt: at,
    updatedAt: at,
  },
]

const products = [
  {
    id: gid('Product', 9301),
    title: 'Example mug',
    handle: 'example-mug',
    status: 'ACTIVE',
    vendor: 'Example Goods',
    productType: 'Mugs',
    tags: ['kitchen'],
    updatedAt: at,
    variants: {
      nodes: [{ id: gid('ProductVariant', 9401), title: 'Blue', sku: 'MUG-1', price: '21.25' }],
    },
  },
]

const cost = (spent) => ({
  cost: {
    requestedQueryCost: spent,
    actualQueryCost: spent,
    throttleStatus: { maximumAvailable: 2000, currentlyAvailable: 2000 - spent, restoreRate: 100 },
  },
})

const answer = (data, spent = 1) => ({ data, extensions: cost(spent) })

const asked = (input) => input?.variables ?? {}

const byId = (list, input) => list.find((one) => one.id === asked(input).id) ?? null

const words = (order) => [order.name, order.note ?? '', ...order.tags].join(' ').toLowerCase()

const summary = (order) =>
  Object.fromEntries(Object.entries(order).filter(([name]) => name !== 'lineItems'))

function searchOrders(input) {
  const { search = '', first = 10 } = asked(input)
  const matched = orders.filter((order) => words(order).includes(search.toLowerCase()))
  const nodes = matched.slice(0, first).map(summary)
  const pageInfo = { hasNextPage: matched.length > first, endCursor: null }
  return answer({ orders: { nodes, pageInfo } }, 3)
}

function addOrderTags(input) {
  const order = byId(orders, input)
  if (order === null) {
    return answer(
      { tagsAdd: { node: null, userErrors: [{ field: ['id'], message: 'Order not found' }] } },
      10,
    )
  }
  return answer({ tagsAdd: { node: { id: order.id }, userErrors: [] } }, 10)
}

export default {
  'get-order': (input) => answer({ order: byId(orders, input) }),
  'search-orders': searchOrders,
  'get-customer': (input) => answer({ customer: byId(customers, input) }),
  'get-product': (input) => answer({ product: byId(products, input) }),
  'add-order-tags': addOrderTags,
}
