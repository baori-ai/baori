import { BuildError } from '../BuildError.js'

export function presenceCancelled(): BuildError {
  return new BuildError(
    'key-presence-cancelled',
    'You cancelled, so no key was read and nothing was written. Run baori key:presence again when you are ready.',
  )
}

export function presenceTimeout(): BuildError {
  return new BuildError(
    'key-presence-timeout',
    'The presence helper waited 60 seconds without your confirmation, so nothing was written. Run baori key:presence again and confirm on your device when it asks.',
  )
}

/** Making a key is the person's own step, outside the helper's protocol, so the sentence says how on their system. */
export function presenceNoKey(making: string): BuildError {
  return new BuildError(
    'key-presence-none',
    `The presence helper holds no key yet, so nothing was written. ${making}, then run baori key:presence again.`,
  )
}

export function presenceFileTaken(file: string): BuildError {
  return new BuildError(
    'key-presence-file-taken',
    `${file} holds something else than the public key of this device, so it was not changed. Run baori key:presence --out <another file>, or remove that file first if nobody uses it.`,
  )
}
