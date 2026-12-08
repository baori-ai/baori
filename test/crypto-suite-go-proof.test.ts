// @obligation AC-5
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const suite = (name: string): string => `internal/cryptojob/suite/${name}`

void test(
  'AC-5: the embedded suite and vendor list are byte-equal to the files in packages/contract/crypto',
  goProof(suite('TestAC5EmbeddedCopiesEqualTheShippedFiles')),
)

void test(
  'AC-5: Load returns the values of the shipped crypto-suite.json',
  goProof(suite('TestAC5LoadReturnsTheShippedSuite')),
)

void test(
  'AC-5: Load returns the shipped version, floor, rotation and stillAccepted entry',
  goProof(suite('TestAC5LoadReturnsTheShippedSettings')),
)

void test(
  'AC-5: Vendor returns the shipped vendor and protocol list',
  goProof(suite('TestAC5VendorReadsTheShippedList')),
)
