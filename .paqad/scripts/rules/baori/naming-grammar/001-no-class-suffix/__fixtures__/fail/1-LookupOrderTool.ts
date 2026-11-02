export class LookupOrderTool extends Tool {
  run({ id }) { return shop.orders.find(id) }
}
