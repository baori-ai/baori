import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

const at = (path: string): string => new URL(`../../${path}`, import.meta.url).pathname

void test('AC-19: the prompts, the anthropic connection, its env key and the grant are present', () => {
  for (const prompt of ['classify-ticket', 'draft-refund-reply'])
    assert.ok(existsSync(at(`app/support/prompts/${prompt}.md`)))
  assert.match(readFileSync(at('config/connections.ts'), 'utf8'), /env\('ANTHROPIC_API_KEY'\)/u)
  assert.match(readFileSync(at('.env.example'), 'utf8'), /^ANTHROPIC_API_KEY=$/mu)
  assert.match(readFileSync(at('config/models.ts'), 'utf8'), /cheap: \[haiku\]/u)
  const manifest = readFileSync(at('app/support/agents/refund/agent.yaml'), 'utf8')
  assert.match(manifest, /anthropic:read/u)
})
