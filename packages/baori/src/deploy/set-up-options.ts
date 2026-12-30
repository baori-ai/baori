/** The options and results of the server set-up behind baori/deploy, and the option names it reads. */
import type { PolicyLimits } from '@baori/signer'

import type { SignImage } from '../cli/build/image/cosign.js'
import type { BuildImage } from '../cli/build/image/docker.js'
import type { RunTool, ToolResult } from '../cli/build/image/run-tool.js'
import type { EstimateScaling } from '../cli/deploy/estimate-scaling.js'
import type { FirstPolicySeams } from '../cli/deploy/first-policy.js'
import type { OnInterrupt } from '../cli/deploy/image/aws-redact.js'

/** Runs Baori's Go deploy program with the arguments it is given and gives its output. There is no default. */
export type GoRunner = (args: readonly string[]) => Promise<ToolResult>

/** What the set-up is asked: the same answers baori deploy takes as flags, plus the seams a caller may replace. */
export interface SetUpOptions extends FirstPolicySeams, EstimateScaling {
  /** server, aws, azure, gcp or digitalocean. */
  readonly target?: string
  /** The runtime's own address the first trust policy is sent to. */
  readonly to?: string
  /** The public key file of the person's presence key, for the first trust policy. */
  readonly presenceKey?: string
  /** The plan limits the first trust policy carries; a policy already kept on this laptop is never changed. */
  readonly limits?: PolicyLimits
  /** production unless named. */
  readonly environment?: string
  readonly company?: string
  /** One application of a company that has more, so two of them share no environment. */
  readonly application?: string
  /** Takes, once, an environment made before environments had an owner. */
  readonly claimEnvironment?: boolean
  /** A reference, env or env:<PREFIX>, never a value. */
  readonly credentials?: string
  readonly account?: string
  readonly region?: string
  readonly state?: string
  /** The cosign private key file that signs the agent image, for an agent image target. */
  readonly signKey?: string
  /** Gives the cost estimate and changes nothing. */
  readonly estimate?: boolean
  /** The project folder; the folder the process runs in unless named. */
  readonly root?: string
  /** A code the caller holds for its own enrolment step: never sent, printed, returned or put in an error here. */
  readonly enrolmentCode?: string
  /** Each progress line, with every secret hidden; nothing is printed unless given. */
  readonly say?: (line: string) => void
  /** Each warning line, with every secret hidden. */
  readonly warn?: (line: string) => void
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly fetch?: typeof fetch
  readonly buildImage?: BuildImage
  readonly signImage?: SignImage
  readonly tool?: RunTool
  /** Drops the temporary payload and signature on an interrupt; the default never ends the process. */
  readonly interrupt?: OnInterrupt
}

/** How the set-up ended: an estimate, a runtime enrolled with this first policy, or one that already held a policy. */
export type SetUpResult =
  | { readonly kind: 'estimate'; readonly line: string; readonly basis: readonly string[] }
  | {
      readonly kind: 'enrolled'
      readonly target: string
      readonly environment: string
      readonly digest: string
      readonly kept: readonly string[]
      readonly said: string
      /** Only when limits were asked: whether the policy in force carries them. */
      readonly limitsApplied?: boolean
    }
  | {
      readonly kind: 'already-enrolled'
      readonly target: string
      readonly environment: string
      readonly digest: string
      readonly kept: readonly string[]
      /** Only when limits were asked: whether the policy in force carries them. */
      readonly limitsApplied?: boolean
    }

/** Every option name the set-up reads; any other is refused. */
export const known: ReadonlySet<string> = new Set([
  'target',
  'to',
  'presenceKey',
  'environment',
  'limits',
  'company',
  'application',
  'claimEnvironment',
  'credentials',
  'account',
  'region',
  'state',
  'signKey',
  'estimate',
  'lanes',
  'reserved',
  'memoryMb',
  'root',
  'enrolmentCode',
  'say',
  'warn',
  'env',
  'fetch',
  'buildImage',
  'signImage',
  'tool',
  'interrupt',
  'presence',
  'clock',
  'random',
])
