// @obligation AC-2
// @obligation AC-3
// @obligation AC-4
// @obligation LW-01
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const deploy = (name: string): string => `cmd/deploy/${name}`
const agentImage = (name: string): string => `cmd/deploy/agentimage/${name}`

void test(
  'AC-2: an agent image not built FROM the pin is refused before any push',
  goProof(deploy('TestAC2AnAgentImageNotBuiltFromThePinIsRefusedBeforeAnyPush')),
)

void test(
  'AC-2: an agent image FROM the pin is pushed with the in-memory login and its digest printed',
  goProof(deploy('TestAC2AnAgentImageFromThePinIsPushedAndItsDigestPrinted')),
)

void test(
  'AC-2: a push missing a right is refused naming it with the scoped policy',
  goProof(deploy('TestAC2APushMissingARightIsRefusedNamingItWithThePolicy')),
)

void test(
  'AC-2: the FROM proof is a layer prefix and refuses before any login',
  goProof(agentImage('TestAC2TheFromProofIsALayerPrefixAndRefusesBeforeAnyLogin')),
)

void test(
  'AC-2: the registry login reads the X-Registry-Auth form and never quotes it',
  goProof(agentImage('TestAC2TheLoginReadsTheRegistryAuthFormAndNeverQuotesIt')),
)

void test(
  'AC-3: a signed agent image that does not match the pin or the key is refused before CreateFunction',
  goProof(
    deploy('TestAC3ASignedAgentImageThatDoesNotMatchThePinOrKeyIsRefusedBeforeCreateFunction'),
  ),
)

void test(
  'AC-4: a valid signed agent image is deployed by digest from attach on',
  goProof(deploy('TestAC4AValidSignedAgentImageIsDeployedByDigestFromAttachOn')),
)

void test(
  'AC-4: a base image digest other than the pin, or another repository, is refused',
  goProof(deploy('TestAC4ABaseImageDigestOtherThanThePinOrAnotherRepositoryIsRefused')),
)

void test(
  'AC-4: the AWS target creates the function from the image by digest',
  goProof(deploy('TestAC4TheAWSTargetCreatesTheFunctionFromTheImageByDigest')),
)

void test(
  'AC-4: the customer repository setting is a name, never a tag',
  goProof(agentImage('TestAC4TheCustomerRepositorySettingIsANameNeverATag')),
)
