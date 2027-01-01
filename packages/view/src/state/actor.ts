export interface Actor {
  readonly kind: string
  readonly name?: string
  /** An OAuth client's id, on a call a client made. */
  readonly client?: string
}

const words: Readonly<Record<string, (actor: Actor) => string>> = {
  'api-key': (actor) => `key ${actor.name ?? 'unnamed'}`,
  system: (actor) => actor.name ?? 'schedule',
  user: (actor) => actor.name ?? 'a signed-in person',
  client: (actor) => actor.name ?? actor.client ?? 'an app',
  none: () => 'no key',
  dev: () => 'dev key',
}

/** Who started a run, in words; a run that names nobody says that it is not recorded. */
export const actorWords = (actor: Actor | undefined): string => {
  if (actor === undefined) return 'not recorded'
  const say = words[actor.kind]
  return say === undefined ? 'not recorded' : say(actor)
}
