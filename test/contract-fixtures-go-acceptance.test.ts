import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const contract = (name: string): string => `internal/contract/${name}`

// @obligation AC-9
void test(
  'AC-9: the Go checker gives every conformance fixture its expected writer and reader result',
  goProof(contract('TestEveryConformanceFixtureGetsItsExpectedWriterAndReaderResult')),
)

// @obligation AC-6
// @obligation AC-9
void test(
  'AC-9: the embedded schema copies equal packages/contract and the committed Go types equal a fresh generator run',
  goProof(
    contract('TestEmbeddedCopiesMatchPackagesContract'),
    contract('TestCommittedTypesEqualAFreshRunOfTheGenerator'),
    contract('TestAPassFixtureDecodesIntoTheGeneratedTypes'),
  ),
)

// @obligation AC-8
void test(
  'AC-8: the Go copies of the seven schemas compile and validate the research examples',
  goProof(contract('TestResearchExamplesValidate')),
)

// @obligation AC-13
void test(
  'AC-13: the Go type generator fails naming a keyword it does not know and writes nothing',
  goProof(
    contract('TestGeneratorFailsClosed'),
    contract('gen/TestAKeywordTheGeneratorDoesNotKnowFailsTheRun'),
  ),
)
