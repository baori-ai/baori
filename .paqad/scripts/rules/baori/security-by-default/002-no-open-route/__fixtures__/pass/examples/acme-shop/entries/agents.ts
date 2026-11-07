import { entry } from 'baori'

import OrderStatus from '../app/support/agents/order-status/OrderStatus.js'

entry.http('/order-status', OrderStatus).public()
