interface Passage {
  readonly text: string
  readonly address: string
  readonly source: { readonly name: string }
}

interface Drafted {
  readonly customer?: { readonly name: string } | undefined
  readonly order: { readonly id: string }
  readonly refund: { readonly amount: number }
  readonly customerNotes: { readonly contacts: number }
  readonly policies: readonly Passage[]
}

interface Facts {
  readonly name: string | undefined
  readonly orderId: string
  readonly amount: number
  readonly contacts: number
  readonly policies: readonly Passage[]
}

export const replyFacts = (c: Drafted): Facts => ({
  name: c.customer?.name,
  orderId: c.order.id,
  amount: c.refund.amount,
  contacts: c.customerNotes.contacts,
  policies: c.policies,
})
