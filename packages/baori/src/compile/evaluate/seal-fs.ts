import fs from 'node:fs'
import { syncBuiltinESMExports } from 'node:module'

const reading = /^(read|open|exists|stat|lstat|access|createRead|opendir|realpath|watch)/

function sealOne(target: object, thrower: () => never): () => void {
  const saved = Object.entries(Object.getOwnPropertyDescriptors(target)).filter(
    ([name, descriptor]) => reading.test(name) && typeof descriptor.value === 'function',
  )
  for (const [name] of saved) {
    Object.defineProperty(target, name, { value: thrower, configurable: true, writable: true })
  }
  return () => {
    for (const [name, descriptor] of saved) Object.defineProperty(target, name, descriptor)
  }
}

/** Makes every filesystem read throw while a mapping runs; returns the undo. */
export function sealFilesystem(thrower: () => never): () => void {
  const undo = [sealOne(fs, thrower), sealOne(fs.promises, thrower)]
  syncBuiltinESMExports()
  return () => {
    for (const restore of undo) restore()
    syncBuiltinESMExports()
  }
}
