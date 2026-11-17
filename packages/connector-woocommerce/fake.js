export { events, headers } from './events.js'

const at = '2026-11-17T09:00:00'
const gmt = '2026-11-17T08:00:00'

const address = {
  first_name: 'Robin',
  last_name: 'Example',
  company: '',
  address_1: '1 Example Street',
  address_2: '',
  city: 'Amsterdam',
  state: '',
  postcode: '1000 AA',
  country: 'NL',
}

const billing = { ...address, email: 'robin.example@example.com', phone: '+31600000000' }

const order = (id, fields) => ({
  id,
  parent_id: 0,
  number: String(id),
  status: 'processing',
  currency: 'EUR',
  date_created: at,
  date_created_gmt: gmt,
  date_modified: at,
  date_modified_gmt: gmt,
  date_paid: at,
  date_completed: null,
  total: '29.35',
  total_tax: '1.35',
  shipping_total: '10.00',
  discount_total: '0.00',
  customer_id: 25,
  customer_note: '',
  payment_method_title: 'Direct bank transfer',
  billing,
  shipping: address,
  line_items: [
    {
      id: 315,
      name: 'Example mug',
      product_id: 794,
      variation_id: 0,
      quantity: 2,
      sku: 'MUG-1',
      price: 9,
      total: '18.00',
    },
  ],
  ...fields,
})

const orders = [
  order(727, { customer_note: 'Please leave at the back door.' }),
  order(728, { status: 'completed', total: '12.00', date_created: '2026-11-16T09:00:00' }),
]

const customers = [
  {
    id: 25,
    date_created: at,
    date_modified: at,
    email: 'robin.example@example.com',
    first_name: 'Robin',
    last_name: 'Example',
    role: 'customer',
    username: 'robin.example',
    is_paying_customer: true,
    billing,
    shipping: address,
  },
]

const products = [
  {
    id: 794,
    name: 'Example mug',
    slug: 'example-mug',
    permalink: 'https://shop.example.com/product/example-mug/',
    type: 'simple',
    status: 'publish',
    sku: 'MUG-1',
    price: '9.00',
    regular_price: '9.00',
    sale_price: '',
    stock_status: 'instock',
    stock_quantity: 40,
    short_description: '<p>A blue mug.</p>',
    date_modified: at,
    categories: [{ id: 9, name: 'Kitchen', slug: 'kitchen' }],
  },
]

const found = (list, id) => {
  const one = id === undefined ? list[0] : list.find((item) => item.id === Number(id))
  if (one === undefined) throw new Error('404 Not Found: Invalid ID.')
  return one
}

const words = (one) =>
  [one.number, one.customer_note, one.billing.first_name, one.billing.last_name, one.billing.email]
    .join(' ')
    .toLowerCase()

const checks = {
  search: (one, value) => words(one).includes(String(value).toLowerCase()),
  status: (one, value) => value === 'any' || one.status === value,
  customer: (one, value) => one.customer_id === Number(value),
  after: (one, value) => one.date_created > value,
  before: (one, value) => one.date_created < value,
}

function searchOrders(input = {}) {
  const matched = orders.filter((one) =>
    Object.entries(checks).every(
      ([name, check]) => input[name] === undefined || check(one, input[name]),
    ),
  )
  const size = Math.min(Number(input.per_page ?? 10), 50)
  const start = (Number(input.page ?? 1) - 1) * size
  return matched.slice(start, start + size)
}

function addOrderNote(input = {}) {
  found(orders, input.id)
  return {
    id: 281,
    author: 'system',
    date_created: at,
    date_created_gmt: gmt,
    note: String(input.note ?? ''),
    customer_note: false,
  }
}

export default {
  'get-order': (input = {}) => found(orders, input.id),
  'search-orders': searchOrders,
  'get-customer': (input = {}) => found(customers, input.id),
  'get-product': (input = {}) => found(products, input.id),
  'add-order-note': addOrderNote,
}
