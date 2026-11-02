export class LookupOrder extends Tool {
  input = z.object({ id: z.string() })
  run({ id }) { return shop.orders.find(id) }
}
