interface Drafted {
  readonly customer?: { readonly name: string } | undefined
  readonly order: { readonly id: string }
  readonly refund: { readonly amount: number }
  readonly customerNotes: { readonly contacts: number }
}

interface Facts {
  readonly name: string | undefined
  readonly orderId: string
  readonly amount: number
  readonly contacts: number
}

export const replyFacts = (c: Drafted): Facts => ({
  name: c.customer?.name,
  orderId: c.order.id,
  amount: c.refund.amount,
  contacts: c.customerNotes.contacts,
})
