export interface Config {
  port: number
  logLevel: string
}

export const config: Config = {
  port: Number(process.env.PORT ?? '3000'),
  logLevel: process.env.LOG_LEVEL ?? 'info',
}
