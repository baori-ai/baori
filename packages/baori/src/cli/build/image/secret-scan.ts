import { closeSync, lstatSync, openSync, readdirSync, readFileSync, readSync } from 'node:fs'
import { join, relative } from 'node:path'

import { imageHoldsSecret, type SecretFinding } from '../../../errors/deploy/image-secret.js'
import {
  highEntropyName,
  looksRandom,
  namedValue,
  pemDetector,
  textDetectors,
} from './secret-detectors.js'

type Found = Pick<SecretFinding, 'line' | 'detector'>

const sniffBytes = 8000
const chunkBytes = 1024 * 1024
const overlapBytes = 64

const lineAt = (text: string, index: number): number => {
  let line = 1
  for (let at = text.indexOf('\n'); at !== -1 && at < index; at = text.indexOf('\n', at + 1)) line++
  return line
}

/** The first secret-shaped value in a text, by the fixed detectors and then the secret-named high-entropy rule. */
export function findInText(text: string): Found | undefined {
  for (const { name, pattern } of textDetectors) {
    const hit = pattern.exec(text)
    if (hit) return { line: lineAt(text, hit.index), detector: name }
  }
  for (const hit of text.matchAll(namedValue())) {
    if (looksRandom(hit[1] ?? ''))
      return { line: lineAt(text, hit.index), detector: highEntropyName }
  }
  return undefined
}

const isBinary = (path: string): boolean => {
  const fd = openSync(path, 'r')
  try {
    const head = Buffer.alloc(sniffBytes)
    return head.subarray(0, readSync(fd, head, 0, sniffBytes, 0)).includes(0)
  } finally {
    closeSync(fd)
  }
}

/** The first PEM private key block in a binary file, read in chunks so a model weight is never held whole. */
export function findPemInBinary(path: string): Found | undefined {
  const fd = openSync(path, 'r')
  try {
    const buffer = Buffer.alloc(chunkBytes + overlapBytes)
    let line = 1
    let from = 0
    for (let read = readSync(fd, buffer, 0, buffer.length, from); read > 0;) {
      const text = buffer.subarray(0, read).toString('latin1')
      const hit = pemDetector.pattern.exec(text)
      if (hit) return { line: line + lineAt(text, hit.index) - 1, detector: pemDetector.name }
      const step = Math.max(read - overlapBytes, 1)
      line += lineAt(text, step) - 1
      from += step
      read = read > overlapBytes ? readSync(fd, buffer, 0, buffer.length, from) : 0
    }
    return undefined
  } finally {
    closeSync(fd)
  }
}

function scanFile(path: string): Found | undefined {
  if (isBinary(path)) return findPemInBinary(path)
  return findInText(readFileSync(path, 'utf8'))
}

function scanTree(root: string, path: string): SecretFinding | undefined {
  const held = lstatSync(path)
  if (held.isSymbolicLink()) return undefined
  if (held.isDirectory()) {
    for (const name of readdirSync(path).sort()) {
      const found = scanTree(root, join(path, name))
      if (found) return found
    }
    return undefined
  }
  const found = scanFile(path)
  return found ? { file: relative(root, path), ...found } : undefined
}

/**
 * Scans every file of the final assembled build context, dotfiles included, before anything goes to Docker. A
 * secret-shaped value refuses the build with the file, the line and the detector, never the value. Binaries and
 * model weights are checked for PEM private key blocks only.
 */
export function scanContext(dir: string): void {
  const found = scanTree(dir, dir)
  if (found) throw imageHoldsSecret(found)
}
