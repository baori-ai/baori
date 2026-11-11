import { BuildError } from '../BuildError.js'

export function webhookString(way: string): BuildError {
  const source = way.includes(':') ? way.slice(way.indexOf(':') + 1) : '<source>'
  return new BuildError(
    'entry-webhook-string',
    `The way in ${way} is not a way string: a webhook is signed, so register it with ` +
      `entry.webhook('${source}', Agent).signedWith('<connection>').`,
  )
}

export function unsignedWebhook(where: string, source: string): BuildError {
  return new BuildError(
    'entry-unsigned-webhook',
    `${where} is not signed, so anyone could start it. Add .signedWith('<connection>') naming the connection ` +
      `whose secret ${source} signs with.`,
  )
}

export function webhookConnection(where: string, connection: string, why: string): BuildError {
  return new BuildError(
    'entry-webhook-connection',
    `${where} is signed with ${connection}, ${why}. Name a connection in config/connections.ts on the webhook ` +
      `driver, or on a connector package that declares a webhook block.`,
  )
}

export function duplicateSource(source: string, first: string, second: string): BuildError {
  return new BuildError(
    'entry-duplicate-source',
    `Two webhooks are named ${source}: one in ${first} and one in ${second}. Give each sender one webhook.`,
  )
}

export function webhookPath(path: string, file: string): BuildError {
  return new BuildError(
    'entry-webhook-path',
    `${file} routes the http path ${path}, and /webhooks is kept for signed webhooks. ` +
      `Register a webhook with entry.webhook, or pick another path.`,
  )
}

export function badBurst(burst: unknown, count: string): BuildError {
  return new BuildError(
    'entry-bad-burst',
    `The group's burst ${String(burst)} is not a whole number at least the count of its rate limit ` +
      `${count}. Give a rate limit and a burst such as 120 for '60/min'.`,
  )
}

export function badRepeatWindow(text: string): BuildError {
  return new BuildError(
    'entry-bad-repeat-window',
    `The repeat window '${text}' is not a whole number of minutes, hours or days. Write it like '12 hours' or '3 days'.`,
  )
}
