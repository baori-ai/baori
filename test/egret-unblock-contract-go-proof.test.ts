import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const contract = (name: string): string => `internal/contract/${name}`

// @obligation AC-01
void test(
  'AC-01: enrol-request fixtures pass and fail in Go with the same server_origin and server_name pair',
  goProof(contract('TestAC01EnrolRequestOriginAndNameInGo')),
)

// @obligation AC-02
void test(
  'AC-02: the Go copies equal packages/contract and Names lists the new schemas',
  goProof(contract('TestAC02GoCopiesEqualPackagesContractAndNamesListTheNewSchemas')),
)

// @obligation AC-02
void test(
  'AC-02: view-link compare and samples pass in Go and the changes purpose is refused',
  goProof(contract('TestAC02ViewLinkPurposesInGo')),
)

// @obligation AC-02
void test(
  'AC-02: the config road request and the location answer are checked in Go, a memory key refused',
  goProof(contract('TestAC02NewRoadsInGo')),
)

// @obligation AC-02
void test(
  'AC-02: the committed Go types equal a fresh run of the generator',
  goProof(contract('TestCommittedTypesEqualAFreshRunOfTheGenerator')),
)
