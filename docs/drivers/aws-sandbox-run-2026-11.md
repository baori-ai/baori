# AWS sandbox run, 23 and 24 November 2026

This is the record of the first layer 3 run of the AWS driver against a real AWS account. It says how the account was
set up, which identity the tests ran as, what each run found, which pull request fixed it, the numbers measured, and how
the account was torn down. The numbers themselves are kept in the open items table of [the AWS driver](aws.md); this
page is the evidence behind them.

## Why it ran as a least-privilege role

A test run as the account's root user proves nothing about a customer, since root may do everything and the driver's
`VerifyAccess` skips the check for it. Every test here ran as an IAM role that held exactly the actions `Needed()`
returns, granted on every resource, so a right missing from `Needed()` fails the test the way it would fail a customer.
The few rights only the test harness needs sat in a separate policy, so the customer's policy stayed an exact copy.

## The account

| Piece               | What it was                                                                                                                                   |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| Account and region  | A sandbox account (302263044092), eu-west-3, not in an AWS Organization                                                                       |
| Operator            | IAM user `baori-sandbox-operator`, one access key, allowed only to assume `baori-deployer`                                                    |
| Deployer            | IAM role `baori-deployer`, trust limited to the operator, sessions of at most 12 hours                                                        |
| Customer's rights   | Inline policy `baori-needed`: exactly `Needed()` on `*` (47 actions on 23 November, 53 after pull request 64)                                 |
| Harness-only rights | Inline policy `test-harness-only`: `rds-data` on the test cluster, `secretsmanager:GetSecretValue` on its secret, `lambda:GetAccountSettings` |
| Database            | Aurora PostgreSQL 17.9 Serverless v2 cluster `baori-sandbox`, minimum 0 and maximum 2 capacity units, auto-pause after 300 s, Data API on     |
| Image               | The runtime image built from `docker/runtime/Dockerfile`, pushed to ECR repository `baori-sandbox` (immutable tags), amd64                    |
| Image signature     | A cosign simple-signing payload for the image digest, signed with a sandbox ECDSA P-256 key the tests trust                                   |
| Cost guard          | AWS budget `baori-sandbox`, 30 USD a month, on the tag `baori:sandbox=nightly`                                                                |

Every resource the run made carried the tag `baori:sandbox=nightly`.

## What each run found

| When        | Test                                       | Result                                                                                                                      | Fixed by        |
| ----------- | ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------- | --------------- |
| 23 November | `TestSandboxColdStart`                     | IAM answered `403 SignatureDoesNotMatch`: requests to the global IAM host were signed for eu-west-3, not us-east-1          | Pull request 62 |
| 23 November | `TestSandboxAuroraResume`, cluster awake   | Passed in 12.3 s                                                                                                            |                 |
| 23 November | `TestSandboxAuroraResume`, cluster paused  | Failed after 3.4 s: AWS names `DatabaseResumingException` in the `x-amzn-ErrorType` header and the store read only the body | Pull request 63 |
| 24 November | `TestSandboxAuroraResume`, cluster paused  | Passed in 15.9 s, the store retrying until the cluster answered                                                             |                 |
| 24 November | `TestSandboxColdStart`                     | IAM refused CreateRole: `Needed()` lacked `iam:TagRole`, which tagging a role on create requires                            | Pull request 64 |
| 24 November | `TestSandboxLifecycleTiming`               | S3 refused every bucket write with `HeadersNotSigned content-md5`: the signer sent Content-MD5 without signing it           | Pull request 64 |
| 24 November | All five measurable tests, after 64 merged | All passed as `baori-deployer`, and CloudTrail held no refused call from the role                                           |                 |

Pull request 64 also fixed what the deploy found once it got further: the ECR repository policy rights Lambda needs,
`apigateway:TagResource`, a table's time to live set while the table was still being created, and the client token
EventBridge Scheduler requires. [The AWS driver](aws.md) describes each fix.

## The final run, 24 November 2026

The deployer held exactly the 53 actions `Needed()` returned on `main` at commit 0d0d160d. Run from `runtime/` with
`go test -tags awssandbox -run 'TestSandbox(ColdStart|AuroraResume|Concurrency|LifecycleTiming|SchedulerLateness)$'
./internal/drivers/aws/sandbox/`, with `BAORI_AWS_BASE_IMAGE` set to the signed sandbox image.

| Item | Test                           | Result                                                                                                          |
| ---- | ------------------------------ | --------------------------------------------------------------------------------------------------------------- |
| A1   | `TestSandboxColdStart`         | Passed. Cold start 1.06 s, warm 85 ms                                                                           |
| A2   | `TestSandboxAuroraResume`      | Passed. 19.8 s from a paused cluster to the store answering                                                     |
| A3   | `TestSandboxConcurrency`       | Passed. Account limit 400, all unreserved; one provisioned copy was accepted in 372 ms                          |
| A5   | `TestSandboxLifecycleTiming`   | Passed. The bucket, its tags and its one-day expiry rule were written as the deployer                           |
| A7   | `TestSandboxSchedulerLateness` | Passed. A wake armed for 12:23:02.2 UTC reached the function at 12:23:28.2 UTC (Lambda's START line), 26 s late |

The A1 cold start differs from the 12.6 s of the earlier run the same day. That run timed the first call of a freshly
published version, which includes Lambda preparing the new image version, while this one woke an environment whose
version Lambda had already prepared. Both samples are kept until more runs say which one a customer meets.

Not run: A6 (`TestSandboxDynamoTTLLag`) can take up to 48 hours and reads and writes table items, which the deployer
holds no right for, so it stays owed (TD-01M80CEXNXVWV4EV8KP4B9Z06P). A4 and A8 cannot be measured yet.

## Teardown

On 24 November 2026, after the final run, everything the run made was deleted: the test environments' functions, APIs,
tables, buckets and log groups; their memory-key secrets, scheduled for deletion with a seven day recovery window; the
Aurora cluster and its instance, without a final snapshot; the ECR repository and its image; the roles
`baori-deployer`, `baori-runtime-eu-west-3` and `baori-scheduler-eu-west-3`; the operator user and its access key; and
the budget.

The teardown also deleted the hand-placed A5 probe object `timing/a5-probe.txt` before it was due to expire, so the A5
expiry timing is owed again and needs a fresh sandbox account.

## Running it again

The steps are the same: a role that holds exactly `Needed()` and nothing else, a separate harness-only policy, a paused
Serverless v2 cluster for A2, a signed image in the account's own ECR, and the environment variables the tests name
when they are missing. Wait 6 to 9 minutes after changing the role before running, since a new right took that long to
reach API Gateway.

[`scripts/aws-sandbox.mjs`](../../scripts/aws-sandbox.mjs) now makes all of that, tagged `baori:sandbox=nightly`, with
the deployer named `sandbox-deployer` and holding the generated scoped policy. Setup and teardown create and delete
IAM users, roles and policies, the Aurora cluster, the ECR repository and the budget, so they need administrator
credentials in the sandbox account (`AdministratorAccess` or the like); the tests and the sweep do not, and run as the
two sandbox roles. A person runs, in this order:

1. `node scripts/aws-sandbox.mjs setup --account <account> --alert-email <address> --dry-run` and reads the plan.
2. The same with `--yes` instead of `--dry-run`, with administrator credentials (add `--github-repo <owner>/<repo>`
   for the manual workflow).
3. Wait 6 to 9 minutes for the new IAM rights to reach every service.
4. `set -a; . ~/.baori-sandbox/env; set +a` (or `node scripts/aws-sandbox.mjs env`), as the deployer role.
5. From `runtime/`, as the deployer role:

   ```sh
   go test -tags awssandbox -run 'TestSandbox(ColdStart|AuroraResume|Concurrency|LifecycleTiming|SchedulerLateness)$' ./internal/drivers/aws/sandbox/
   ```

6. `node scripts/aws-sandbox.mjs sweep --account <account> --yes` as the `sandbox-sweeper` role.
7. `node scripts/aws-sandbox.mjs teardown --account <account> --yes`, with administrator credentials again.

On a new account the cost allocation tag `baori:sandbox` cannot be activated until AWS has seen it on a resource,
which can take up to 24 hours. Setup then warns and carries on; until the tag is active the budget's tag filter matches
nothing, so the budget reads zero. Run setup again the next day, or activate the tag under Billing, Cost allocation
tags.
