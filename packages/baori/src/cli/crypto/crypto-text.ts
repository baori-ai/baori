import type { CryptoReport } from '@baori/contract/crypto'

/** The one line a connection is shown with: what was really agreed, never a guess. */
export function connectionText(c: CryptoReport['connections'][number]): string {
  const tls = `TLS ${c.tlsVersion}`
  if (!c.postQuantum && c.tlsVersion === '1.2') return `${tls}, no post-quantum`
  const exchange = c.keyExchange === 'not-recorded' ? '' : `, ${c.keyExchange}`
  return `${tls}${exchange}, ${c.postQuantum ? 'post-quantum key exchange' : 'no post-quantum'}`
}

const when = (value: string | null): string => value ?? 'none'

const keyOf = (k: CryptoReport['keys'][number]): CryptoReport['keys'][number] => ({
  purpose: k.purpose,
  keyId: k.keyId,
  algorithm: k.algorithm,
  generation: k.generation,
  validFrom: k.validFrom,
  announceAt: k.announceAt,
  validTo: k.validTo,
  nextChangeDue: k.nextChangeDue,
  overdue: k.overdue,
})

const connectionOf = (
  c: CryptoReport['connections'][number],
): CryptoReport['connections'][number] => ({
  destination: c.destination,
  class: c.class,
  tlsVersion: c.tlsVersion,
  keyExchange: c.keyExchange,
  postQuantum: c.postQuantum,
  observedAt: c.observedAt,
})

/**
 * Copies only the fields the report is defined to hold, so an extra field a server sent can never be
 * printed. The shape holds names, key ids, dates and counts and no key material.
 */
export function plainReport(r: CryptoReport): CryptoReport {
  return {
    suite: r.suite,
    floor: r.floor,
    effectiveFloor: r.effectiveFloor,
    jobs: r.jobs.map(({ job, algorithm }) => ({ job, algorithm })),
    stillAccepted: r.stillAccepted.map(({ job, algorithm, endDate }) => ({
      job,
      algorithm,
      endDate,
    })),
    vendorSchemes: r.vendorSchemes.map(({ name, algorithm, kind, inUse }) => ({
      name,
      algorithm,
      kind,
      inUse,
    })),
    spare: null,
    spareText: 'no spare yet',
    connections: r.connections.map(connectionOf),
    keys: r.keys.map(keyOf),
    relock: { running: r.relock.running, keyId: r.relock.keyId, remaining: r.relock.remaining },
    singleLockRecords: r.singleLockRecords,
    keyStore: { backend: r.keyStore.backend, persistent: r.keyStore.persistent },
    strict: { floor: r.strict.floor, requestLocks: r.strict.requestLocks },
    generatedAt: r.generatedAt,
  }
}

/** The report as plain lines for a person. */
export function cryptoLines(report: CryptoReport): string[] {
  const r = plainReport(report)
  const lines = [
    `Suite version: ${r.suite}`,
    `Floor: ${r.floor} (in use: ${r.effectiveFloor})`,
    'Jobs:',
    ...r.jobs.map((j) => `  ${j.job}: ${j.algorithm}`),
    'Still accepted:',
    ...(r.stillAccepted.length === 0
      ? ['  none']
      : r.stillAccepted.map((a) => `  ${a.job}: ${a.algorithm} until ${a.endDate}`)),
    'Vendor schemes:',
    ...r.vendorSchemes.map(
      (v) => `  ${v.name}: ${v.algorithm} (${v.kind}, ${v.inUse ? 'in use' : 'not in use'})`,
    ),
    'Connections:',
    ...(r.connections.length === 0
      ? ['  not yet seen: no agreement yet']
      : r.connections.map(
          (c) => `  ${c.destination} (${c.class}): ${connectionText(c)}, seen ${c.observedAt}`,
        )),
    'Keys:',
    ...(r.keys.length === 0
      ? ['  none']
      : r.keys.map(
          (k) =>
            `  ${k.purpose} ${k.keyId} (${k.algorithm}, generation ${k.generation}): from ${k.validFrom}, ` +
            `next change due ${when(k.nextChangeDue)}${k.overdue ? ', OVERDUE' : ''}`,
        )),
    `Re-lock: ${r.relock.running ? `running, ${String(r.relock.remaining)} left` : 'not running'}`,
    `Records with a single customer lock: ${String(r.singleLockRecords)}`,
    `Key store: ${r.keyStore.backend}, ${r.keyStore.persistent ? 'persistent' : 'not persistent'}`,
    `Stricter setting: floor ${when(r.strict.floor)}, ${String(r.strict.requestLocks)} request lock(s)`,
    `Spare long-lived algorithm: ${r.spareText}`,
  ]
  return lines
}
