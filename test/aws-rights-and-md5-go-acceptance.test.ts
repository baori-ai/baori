import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const driver = (name: string): string => `internal/drivers/aws/driver/${name}`

void test(
  'AC-1: the rights list holds the tag and image pull rights and no right the driver never calls',
  goProof(driver('TestAC1NeededHoldsEveryRightTheDriverCallsAndNoOther')),
)

void test(
  'AC-2: the runtime role writes only its own log groups and pulls no image',
  goProof(driver('TestAC2TheRuntimeRoleWritesOnlyItsOwnLogGroupsAndPullsNoImage')),
)

void test(
  'AC-3: content-md5 is signed when it is sent and only then',
  goProof('internal/sigv4/TestAC3ContentMD5IsSignedWhenItIsSentAndOnlyThen'),
)

void test(
  'AC-3: an unsigned content-md5 is refused as S3 does',
  goProof('internal/sigv4/TestAC3AnUnsignedContentMD5IsRefusedAsS3Does'),
)

void test(
  'AC-4: every bucket write signs its content-md5',
  goProof('internal/drivers/aws/s3/TestAC4EveryBucketWriteSignsItsContentMD5'),
)
