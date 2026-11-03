export interface Shop {
  findOrder(id: string): Promise<unknown>
}

export const shopHost = 'shop.example.com'
