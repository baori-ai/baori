const { env } = process

export const secrets = {
  shopToken: env.SHOP_TOKEN ?? '',
  paymentsToken: env['PAYMENTS_TOKEN'] ?? '',
}

export const hasSecrets = (): boolean => secrets.shopToken !== ''
