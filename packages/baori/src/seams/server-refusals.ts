/** The server refusals of FR-5 as the laptop says them: one code and one sentence each. */
import { BuildError } from '../errors/BuildError.js'

/** The server refusals of the first policy, the pinned rollback, the pull, the run log, the retired changes view and a
 * desired state naming a pulled release. */
export const serverRefusalCodes = [
  'first-policy-no-setting',
  'first-policy-digest-mismatch',
  'first-policy-already-enrolled',
  'rollback-target-pulled',
  'rollback-expired',
  'rollback-not-serving',
  'pull-not-person',
  'pull-unknown-release',
  'pull-serving-release',
  'pull-expired',
  'pull-policy-changed',
  'run-log-unsigned',
  'run-log-not-allowed',
  'run-log-expired',
  'run-log-replay',
  'view-link-purpose-retired',
  'desired-release-pulled',
  'pull-not-serving',
] as const

/** One server refusal code of FR-5. */
export type ServerRefusalCode = (typeof serverRefusalCodes)[number]

/** The sentence of each server refusal: the fix, with no key, digest or person in it. */
export const serverRefusalSentences: Readonly<Record<ServerRefusalCode, string>> = {
  'first-policy-no-setting':
    'This server has no first policy digest set. Run baori deploy again so it sets BAORI_TRUST_POLICY_DIGEST, then send the policy.',
  'first-policy-digest-mismatch':
    'Send the first policy whose digest baori deploy set on this server, or run baori deploy again.',
  'first-policy-already-enrolled':
    'This server already holds a trust policy. Change it with baori policy:send signed under the policy in force.',
  'rollback-target-pulled': 'Pick another release; this one was pulled and never serves again.',
  'rollback-expired': 'Run baori rollback again; this request expired.',
  'rollback-not-serving':
    'Run baori rollback again; the serving release changed after the request was signed.',
  'pull-not-person':
    'Sign the pull yourself with your presence key; a test key or CI cannot pull a release.',
  'pull-unknown-release':
    'Pull only a release this environment approved that the server still holds.',
  'pull-serving-release':
    'This release is serving now. Roll back or release another one first, then pull it.',
  'pull-expired': 'Run baori pull again; this request expired.',
  'pull-policy-changed': 'Run baori pull again under the trust policy this server holds now.',
  'run-log-unsigned': 'Read the run log with baori logs, which signs the read.',
  'run-log-not-allowed':
    'Read the run log with a key the trust policy allows to release to this environment.',
  'run-log-expired': 'Run baori logs again; this read expired.',
  'run-log-replay': 'Run baori logs again; each read works once.',
  'view-link-purpose-retired': 'Open the names view from Egret; the changes view is gone.',
  'desired-release-pulled': 'This release was pulled and never serves again. Release another one.',
  'pull-not-serving':
    'Run baori pull again; the serving release changed after the request was signed.',
}

/** The BuildError of a server refusal, with its one sentence. */
export function serverRefusal(code: ServerRefusalCode): BuildError {
  return new BuildError(code, serverRefusalSentences[code])
}
