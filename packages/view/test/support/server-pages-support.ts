import { execFileSync, spawn } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'

import type { Page } from 'playwright'

const root = join(import.meta.dirname, '..', '..', '..', '..')

/** The Egret origin the page server pins for its viewing link page. */
export const EGRET = 'https://egret.example'

export type Theme = 'light' | 'dark'

export interface Served {
  readonly origin: string
  readonly release: string
  readonly widening: string
  readonly codes: Readonly<Record<'ada' | 'grace' | 'expired', string>>
  readonly stop: () => Promise<void>
}

export interface PageServer {
  readonly start: () => Promise<Served>
  readonly remove: () => void
}

/** Builds the Go page server once; each start is a server of its own, with its own people, codes and passkeys. */
export const buildPageServer = (): PageServer => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-pageserver-build-'))
  const binary = join(folder, 'pageserver')
  const source = './internal/egret/passkey/testdata/pageserver'
  execFileSync('go', ['build', '-o', binary, source], {
    cwd: join(root, 'runtime'),
    stdio: ['ignore', 'inherit', 'inherit'],
  })
  const start = async (): Promise<Served> => {
    const child = spawn(binary, { stdio: ['pipe', 'pipe', 'inherit'] })
    const ended = new Promise<void>((resolve) => {
      child.once('close', () => {
        resolve()
      })
    })
    for await (const line of createInterface({ input: child.stdout })) {
      const said = JSON.parse(line) as Omit<Served, 'stop'>
      const stop = (): Promise<void> => {
        child.stdin.end()
        return ended
      }
      return { ...said, stop }
    }
    throw Error('the page server ended before it said where it serves')
  }
  return {
    start,
    remove: () => {
      rmSync(folder, { recursive: true, force: true })
    },
  }
}

export interface Authenticator {
  /** How many passkeys the authenticator holds, discoverable or not. */
  readonly held: () => Promise<number>
}

/** Gives the page a virtual authenticator that keeps discoverable passkeys and always says yes, as Touch ID would. */
export const withAuthenticator = async (page: Page): Promise<Authenticator> => {
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  })
  return {
    held: async () =>
      (await cdp.send('WebAuthn.getCredentials', { authenticatorId })).credentials.length,
  }
}

const tokens = readFileSync(join(root, 'packages', 'tokens', 'src', 'tokens.css'), 'utf8')

/** The colour a token has in a theme, read from the tokens source and written as a browser computes it. */
export const tokenColour = (name: string, theme: Theme): string => {
  const value = new RegExp(`--color-${name}:\\s*([^;]+);`, 'u').exec(tokens)?.[1] ?? ''
  const other = /^var\(--color-([\w-]+)\)$/u.exec(value)?.[1]
  if (other !== undefined) return tokenColour(other, theme)
  const hex = /#([\da-f]{6}), #([\da-f]{6})/u.exec(value)?.[theme === 'light' ? 1 : 2]
  if (hex === undefined) throw Error(`--color-${name} holds no light and dark colour`)
  const part = (at: number): string => String(Number.parseInt(hex.slice(at, at + 2), 16))
  return `rgb(${part(0)}, ${part(2)}, ${part(4)})`
}
