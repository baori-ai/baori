export interface Actor {
  readonly kind: string
  readonly name?: string
}

const words: Readonly<Record<string, (actor: Actor) => string>> = {
  'api-key': (actor) => `key ${actor.name ?? 'unnamed'}`,
  system: (actor) => actor.name ?? 'schedule',
  none: () => 'no key',
  dev: () => 'dev key',
}

export const actorWords = (actor: Actor | undefined): string => {
  if (actor === undefined) return 'not recorded'
  const say = words[actor.kind]
  return say === undefined ? 'not recorded' : say(actor)
}
