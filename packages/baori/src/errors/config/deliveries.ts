import { BuildError } from '../BuildError.js'

/** The catalog entries of the delivery addresses baori.config.ts declares. */
export const deliveryCodes = [
  'delivery-bad-block',
  'delivery-bad-name',
  'delivery-bad-url',
  'delivery-url-credentials',
  'delivery-secret-value',
  'delivery-duplicate',
  'delivery-secret-reserved',
  'delivery-secret-shared',
] as const

const where = (name: string): string =>
  `The delivery address ${JSON.stringify(name)} in baori.config.ts`

export function badDeliveries(why: string): BuildError {
  return new BuildError(
    'delivery-bad-block',
    `baori.config.ts sets deliveries, but ${why}. Write deliveries: { <name>: { url: 'https://...', secret: '<SECRET_NAME>' } }.`,
  )
}

export function badDeliveryName(name: string): BuildError {
  return new BuildError(
    'delivery-bad-name',
    `${where(name)} has a name that is not allowed. A name is lowercase letters, digits and hyphens, starts with a letter and is at most 64 characters, such as crm-hook.`,
  )
}

export function badDeliveryUrl(name: string, why: string): BuildError {
  return new BuildError(
    'delivery-bad-url',
    `${where(name)} has a url that ${why}. Give a full https url with a lowercase host, such as https://hooks.example.com/baori.`,
  )
}

export function deliveryCredentials(name: string): BuildError {
  return new BuildError(
    'delivery-url-credentials',
    `${where(name)} has a url with a user name or password in it. Take them out of the url and sign with the secret instead.`,
  )
}

export function deliverySecretValue(name: string): BuildError {
  return new BuildError(
    'delivery-secret-value',
    `${where(name)} gives a secret that is not an environment variable name. Write only the name, such as CRM_HOOK_SECRET, and set its value in the environment of the guard.`,
  )
}

export function duplicateDelivery(first: string, second: string): BuildError {
  return new BuildError(
    'delivery-duplicate',
    `The delivery addresses ${JSON.stringify(first)} and ${JSON.stringify(second)} in baori.config.ts give the same url. Declare each url once, under one name.`,
  )
}

export function reservedDeliverySecret(name: string): BuildError {
  return new BuildError(
    'delivery-secret-reserved',
    `${where(name)} names a secret that starts with BAORI_, which Baori keeps for its own settings. Pick another name, such as CRM_HOOK_SECRET.`,
  )
}

export function sharedDeliverySecret(first: string, second: string): BuildError {
  return new BuildError(
    'delivery-secret-shared',
    `The delivery addresses ${JSON.stringify(first)} and ${JSON.stringify(second)} in baori.config.ts name the same secret. Give each address its own secret name.`,
  )
}

export function badPreviousPair(name: string): BuildError {
  return new BuildError(
    'delivery-bad-block',
    `${where(name)} gives only one of previousSecret and previousUntil. Give both, or neither.`,
  )
}

export function reservedPreviousSecret(name: string): BuildError {
  return new BuildError(
    'delivery-secret-reserved',
    `${where(name)} names a previousSecret that starts with BAORI_, which Baori keeps for its own settings. Pick another name, such as CRM_HOOK_SECRET_OLD.`,
  )
}

export function sharedPreviousSecret(first: string, second: string): BuildError {
  return new BuildError(
    'delivery-secret-shared',
    `The delivery addresses ${JSON.stringify(first)} and ${JSON.stringify(second)} in baori.config.ts name the same secret, one of them as a previousSecret. Give each address its own secret names.`,
  )
}

export function samePreviousSecret(name: string): BuildError {
  return new BuildError(
    'delivery-secret-shared',
    `${where(name)} gives a previousSecret equal to its secret. Name the retiring secret in previousSecret and the new one in secret.`,
  )
}

export function badPreviousUntil(name: string, why: string): BuildError {
  return new BuildError(
    'delivery-bad-block',
    `${where(name)} gives a previousUntil that ${why}. Write a date-time such as 2026-12-20T00:00:00Z that is in the future and at most 30 days ahead, or take previousSecret out.`,
  )
}
