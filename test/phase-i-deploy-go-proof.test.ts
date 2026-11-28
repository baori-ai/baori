import assert from 'node:assert/strict'
import { test } from 'node:test'

import { goTests } from './phase-i/go-proof.js'

// @obligation AC-10
// @obligation AC-11
void test('AC-10 AC-11: deploy stops on a pin signature mismatch and on an empty release key, installing nothing', () => {
  const pin = goTests('./cmd/deploy/', '^TestAC1[01]')
  assert.ok(pin.ok, pin.output)
})

// @obligation AC-17
// @obligation AC-18
void test('AC-17 AC-18: the AWS target installs the connector from the same pin and rolls back a failed install', () => {
  const driver = goTests('./internal/drivers/aws/driver/', '^TestAC1[78]')
  assert.ok(driver.ok, driver.output)
  const deploy = goTests('./cmd/deploy/', '^TestAC1[78]')
  assert.ok(deploy.ok, deploy.output)
})
