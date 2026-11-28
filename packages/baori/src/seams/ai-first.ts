/**
 * The Phase I seams, frozen before the slices start (FR-13). Types only: each slice builds against these and the
 * lead changes them. Built on the generated contract types (state.json, environments.json, receipt.json).
 */
import type { BaoriState, EnvironmentsDoc, Receipt } from '@baori/contract'

export type { BaoriState, EnvironmentsDoc } from '@baori/contract'

/** A refusal with a stable code and the next step in plain words. */
export interface SeamError {
  code: string
  next_step: string
}

/** Writes the committed host sandbox settings and checks the sandbox can start (I6). */
export interface SandboxSettingsWriter {
  write(
    root: string,
    hosts: readonly ('claude-code' | 'codex')[],
  ): Promise<{ written: readonly string[] }>
  /** Codes: sandbox_unavailable, sandbox_settings_unwritable. */
  check(root: string): Promise<{ ok: true } | ({ ok: false } & SeamError)>
}

/** What baori create needs from outside: the sandbox writer, git, the clock and a temp folder (I5). */
export interface CreateSeams {
  sandbox: SandboxSettingsWriter
  git: { commit(root: string, paths: readonly string[], message: string): Promise<void> }
  clock: () => Date
  /** create writes here, then moves into place. */
  tempDir: () => Promise<string>
}

/** True only for a committed .baori/set-aside (I31). */
export interface SetAsideReader {
  isSetAside(root: string): Promise<boolean>
}

/** Writes .baori/state.json and its heartbeat (I13). */
export interface StateWriter {
  write(root: string, state: BaoriState): Promise<void>
  heartbeat(root: string, at: Date): Promise<void>
}

/** Reads .baori/state.json; a pid counts only on this boot and before expiry (I13). */
export interface StateReader {
  read(root: string, now: Date, bootId: string): Promise<BaoriState | null>
}

/** One stage record of the bundled Paqad, as the session receipt reads it (I14). */
export interface PaqadStageRecord {
  /** The Paqad change id, an uppercase ULID. */
  readonly change: string
  readonly stage: string
  readonly lane: Receipt['build']['lane']
  readonly outcome: 'running' | 'passed' | 'failed' | 'paused'
  /** UTC, ending in Z. */
  readonly recorded_at: string
  readonly elapsed_ms?: number
}

/** The grant lines of a session receipt (receipt.json grant). */
export type GrantSummary = Receipt['grant']

/** Where the session receipt reads from (I14). */
export interface ReceiptSources {
  paqadRecords(root: string): Promise<readonly PaqadStageRecord[]>
  caseFiles(root: string): Promise<readonly string[]>
  grant(root: string): Promise<GrantSummary | null>
}

/** One environment after a branch or tag is resolved through the environments file (I23). */
export interface ResolvedEnvironment {
  /** The resolved name: feature/Invoice_Bot gives feature-invoice-bot. */
  readonly name: string
  /** branch or tag: a route matched; default: no file, one environment named for the current target. */
  readonly from: 'branch' | 'tag' | 'default'
  readonly environment: EnvironmentsDoc['environments'][string]
  readonly expires_after_days?: number
}

/** Loads and resolves the environments file (I23). */
export interface EnvironmentsFile {
  /** An absent file gives one environment named for the current target. */
  load(root: string): Promise<EnvironmentsDoc>
  resolve(doc: EnvironmentsDoc, branch: string): ResolvedEnvironment | SeamError
}

/** The keep-awake record Paqad writes and the band reads (AF-D168). */
export interface KeepAwakeRecord {
  schema_version: 1
  held: boolean
  started_at: string
  limit_ms: number
  released_reason?: 'finished' | 'failed' | 'crashed' | 'time_limit'
}

/** What baori erase subject reports (I32). Never a name, email or id. */
export interface EraseSubjectReport {
  request_ref: string
  /** Salted, never a name, email or id. */
  subject_fingerprint: string
  parts: readonly { part: string; erased: number; failed: number; next_step?: string }[]
  still_held: readonly { where: 'signed_release' | 'backup'; until: string }[]
}

/** Stores a pasted connector key and gives back only its masked form (I24, I28). */
export interface PasteKeySink {
  put(connector: string, field: string, value: string): Promise<{ masked: string }>
}
