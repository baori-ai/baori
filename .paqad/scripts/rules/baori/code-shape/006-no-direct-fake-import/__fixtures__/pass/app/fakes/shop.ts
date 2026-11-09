/** The shop, in process. */
export const shop = { order: (id: string) => ({ id }) }

/** The shop as a tool reaches it. */
export type Shop = typeof shop
