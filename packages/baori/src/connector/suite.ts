import assert from 'node:assert/strict'
import { test } from 'node:test'

import { fakeFindings } from './checks-fake.js'
import { mcpFindings } from './checks-mcp.js'
import { readPackage, rules, shapeFindings, type Finding, type Rule } from './checks-shape.js'
import { signingFindings } from './checks-signing.js'

/**
 * Every failed check of the connector package in a folder, none when it conforms. The checks that
 * run the fake are made only once the data is sound, so one defect gives one rule.
 */
export async function connectorFindings(folder: string): Promise<Finding[]> {
  const signing = signingFindings(folder)
  if (signing.length > 0) return signing
  const pack = readPackage(folder)
  if ('rule' in pack) return [pack]
  if ('mcp' in pack) return mcpFindings(pack)
  const shape = shapeFindings(pack)
  return shape.length > 0 ? shape : fakeFindings(pack)
}

/** The sentences of the findings that break one rule. */
export function brokenBy(findings: readonly Finding[], rule: Rule): string[] {
  return findings.filter((one) => one.rule === rule).map(({ sentence }) => sentence)
}

/**
 * Registers the conformance suite for the connector package in a folder as node:test checks, one
 * per rule: shape, hosts declared, every write marked, every write's idempotency stated, the fake
 * answers every tool, no secret in any output, and a signing method for the events it sends. A
 * package runs it in its own test.
 */
export function connectorSuite(folder: string): void {
  const findings = connectorFindings(folder)
  for (const rule of Object.values(rules)) {
    void test(`connector suite: ${rule}`, async () => {
      const broken = brokenBy(await findings, rule)
      assert.equal(broken.length, 0, broken.join('\n'))
    })
  }
}
