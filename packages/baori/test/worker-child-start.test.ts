import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { test } from 'node:test'

/**
 * Each worker call runs in a fresh sealed child, so whatever the child does while it loads is paid once per step.
 * Compiling the contract's JSON Schemas at import cost about 200 ms of CPU per child, which made every worker step
 * take seconds on a busy CI runner. The schemas now compile on first use; this counts what loading the child compiles.
 */
const ajvCore = createRequire(import.meta.resolve('@baori/contract'))('ajv/dist/core.js') as {
  default: { prototype: { compile: (...args: unknown[]) => unknown } }
}

const compiledAtLoad = async (): Promise<number> => {
  const proto = ajvCore.default.prototype
  const compile = proto.compile
  let count = 0
  proto.compile = function counted(this: unknown, ...args: unknown[]) {
    count += 1
    return compile.apply(this, args)
  }
  try {
    await import('../src/worker/sealed/child-main.js')
  } finally {
    proto.compile = compile
  }
  return count
}

void test('loading a sealed worker child compiles at most one schema, so a worker step does not pay for the whole contract', async () => {
  assert.ok((await compiledAtLoad()) <= 1)
})
