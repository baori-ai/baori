interface Shop {
  findOrder(id: string): Promise<unknown>
}

const shop: Shop = {
  findOrder: async (id) => ({ id }),
}

export { shop as default }
