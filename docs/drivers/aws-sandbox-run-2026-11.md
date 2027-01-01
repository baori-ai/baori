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
`go test -tags awssandbox -run 'TestSandbox(ColdStart|AuroraResume|Concurrency|LifecycleTiming|SchedulerLateness)/drivers/aws/sandbox/`, with `BAORI_AWS_BASE_IMAGE` set to the signed sandbox image.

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

## The scoped run with the sandbox tooling, 24 November 2026 (evening)

After pull requests 66 to 70 merged (`main` at 837aab3f), the sandbox was set up again in the same account with
`node scripts/aws-sandbox.mjs setup --github-repo baori-ai/baori`, run as the account's root user. This time the tests
ran as `sandbox-deployer`, holding the scoped policy that `cmd/awspolicy` generates from `Needed()` (IAM rights only on
`role/baori-*`, `iam:PassRole` only to Lambda and the scheduler, the ECR rights only on the sandbox repository), plus
the harness-only policy. The operator reached the role with an access key and an MFA code; the GitHub OIDC trust is in
place for the nightly workflow, which has not run while GitHub Actions is blocked by billing. No test was refused a
right, so the scoped policy holds for everything these tests do.

| Item | Test                           | Result                                                                                                          |
| ---- | ------------------------------ | --------------------------------------------------------------------------------------------------------------- |
| A1   | `TestSandboxColdStart`         | Passed. Cold start 1.03 s, warm 65 ms                                                                           |
| A2   | `TestSandboxAuroraResume`      | Passed in 32.7 s from the new cluster's first pause, 2.3 s inside the store's 35 s resume budget                |
| A3   | `TestSandboxConcurrency`       | Passed. Account limit 400, all unreserved; one provisioned copy was accepted in 289 ms                          |
| A4   | `TestSandboxWebSocketLimits`   | Failed at its first dial: API Gateway answered the WebSocket upgrade with 502, so no limit was measured         |
| A5   | `TestSandboxLifecycleTiming`   | Passed. The bucket, its tags and its one-day expiry rule were written as the deployer                           |
| A7   | `TestSandboxSchedulerLateness` | Passed. A wake armed for 18:50:38.0 UTC reached the function at 18:51:21.2 UTC (Lambda's START line), 43 s late |
| A8   | `TestSandboxStreamingCeiling`  | Not run: it needs an image built with a plan whose run waits and a keys file, which setup does not build        |

What the run found:

- **A4: WebSocket connections are refused on real AWS.** API Gateway calls the function for `$connect`, and the
  runtime's Lambda entry point (`runtime/internal/drivers/aws/lambdart`) neither answers with a 2xx `statusCode` nor
  hands the route event to the guard, so API Gateway refuses every connection with 502. The broadcaster cannot accept a
  client on AWS until it does. This confirms TD-01M86VNJ400XH15GRSK9YDB4FV, which predicted it from the emulator run.
- **A2: the resume came close to the budget.** Earlier resumes took 15.9 s, 18.7 s and 19.8 s; this first resume of a
  fresh cluster took 32.7 s. One slower resume would make the first statement after an auto-pause fail with
  `ErrResuming`. Four samples are too few to set the budget from, but the margin is no longer comfortable.
- **A7: the lateness spreads.** Three single samples read 21 s, 26 s and 43 s. More runs are needed before a number is
  stated.
- **The tooling's first real run** needed three workarounds, recorded in TD-01M87576FMQ5Y9MSPS83WAYSVV: IAM refused the
  deployer role's trust policy while the new operator user was still propagating (running setup again passed); the
  runtime image does not build behind a TLS-inspecting proxy, so it was built and pushed by hand with the proxy's CA
  added, and setup then found it; and cosign 3.1 refuses offline `sign-blob --output-signature` unless
  `--new-bundle-format=false` is also passed.
- The first attempt at A1 failed with S3 `409 OperationAborted` because A4 was started in a second `go test` process
  at the same second; the sandbox names each environment from the company name, which carries the time to the second,
  so the two runs likely chose the same bucket. Run alone, A1 passed. Run the sandbox tests in one process.

The sandbox stays up for the nightly workflow: the scoped and harness policies, the sweeper role, the OIDC trust, the
Aurora cluster (paused between runs), the ECR repository with the signed image, and the budget. The sweep has not run
yet, so the test environments' tables, buckets, secrets and log groups are still in the account, tagged
`baori:sandbox=nightly`.

## Further real-AWS testing, 24 November 2026 (late evening)

To find as many faults as possible in one pass, the shared suites and the customer's deploy command were run against
the same sandbox.

| What ran                                                            | As                 | Result                                                                                                                             |
| ------------------------------------------------------------------- | ------------------ | ---------------------------------------------------------------------------------------------------------------------------------- |
| The front desk conformance suite on real DynamoDB                   | administrator      | Passed in 90 s                                                                                                                     |
| The store conformance suite on the real RDS Data API and Aurora     | administrator      | Passed in full; each fresh store takes 13 to 15 s to open, since its migrations run through the Data API                           |
| `go run ./cmd/deploy --target aws` (deploy, deploy again, estimate) | `sandbox-deployer` | Deployed; the second deploy took 5.4 s and repeated nothing; `--rollback` refused correctly with one release                       |
| `baori deploy --target aws` (the CLI)                               | `sandbox-deployer` | Cannot deploy: TD-01M87HTMACH6NQG3H7T7JRXY6X                                                                                       |
| Calls to the deployed front door                                    | none               | Every path answered 200 with the image's fixed body, `POST /api/runs` without a key included: TD-01M87HTKWDEX570Y91D63Y8EPY        |
| `node scripts/aws-sandbox.mjs sweep`                                | `sandbox-sweeper`  | Deleted the finished environments' tables, buckets and secrets and set their log retention; it skips data younger than `--min-age` |

The suites ran through temporary adapter tests that were not committed (TD-01M87HTNKK4EHXD9PHTH5VQF41). A first run of
the store suite failed in every test because the adapter left the Data API endpoint empty; the guard derives it from
the region (`cmd/guard/store_dataapi.go`), so that was the adapter's fault, not the store's. Later failures were the
administrator's console session expiring mid-run (`ExpiredTokenException`), and every such test passed when run again.

The faults found, each recorded as a tech-debt item:

- **The front door, the WebSocket API and the wakes never reach the guard on Lambda** (high,
  TD-01M87HTKWDEX570Y91D63Y8EPY). `lambdart` proxies only IAM-signed function address requests; everything else gets
  the fixed 200 answer. A deployed app serves no API through its public address and runs nothing when a wake fires.
- **`baori deploy --target aws` cannot deploy from the CLI** (high, TD-01M87HTMACH6NQG3H7T7JRXY6X): it rewrites
  `--credentials env` as "the environment variable env", has no `--account` or `--region`, and ignores `--state` for
  AWS without saying so.
- **Two image signature formats** (medium, TD-01M87HTMR7E7NW8XV6ZTKWDP0T): the CLI wants a cosign bundle, the
  sandbox tooling and `imagesig` a plain signature, and the CLI reports any verification failure as a wrong key.
- **The deploy estimate prices every region at us-east-1 rates** and prints an unrounded float (low,
  TD-01M87HTN6ACA9V37RCN3RD8VRE).

The environment the deploy command made (`baori-zzgo-production-*`) was removed by hand afterwards, there being no
remove command for a customer to run, and the sweep then deleted its data.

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
   Behind a TLS-inspecting proxy, add `--ca-file <proxy CA PEM>`: the image build trusts it in its build stages
   alone, never in the runtime image. The build gets that file only, nothing beside it. If IAM still refuses the deployer role's trust policy with `Invalid principal`
   while the new operator user propagates, setup tries `create-role` again for about a minute and prints each attempt.
3. Wait 6 to 9 minutes for the new IAM rights to reach every service.
4. `set -a; . ~/.baori-sandbox/env; set +a` (or `node scripts/aws-sandbox.mjs env`), as the deployer role.
5. From `runtime/`, as the deployer role:

   ```sh
   go test -tags awssandbox -run 'TestSandbox(ColdStart|AuroraResume|Concurrency|LifecycleTiming|SchedulerLateness|FrontDeskConformance|StoreConformance)$' ./internal/drivers/aws/sandbox/
   ```

6. `node scripts/aws-sandbox.mjs sweep --account <account> --yes` as the `sandbox-sweeper` role.
7. `node scripts/aws-sandbox.mjs teardown --account <account> --yes`, with administrator credentials again.

On a new account the cost allocation tag `baori:sandbox` cannot be activated until AWS has seen it on a resource,
which can take up to 24 hours. Setup then warns and carries on; until the tag is active the budget's tag filter matches
nothing, so the budget reads zero. Run setup again the next day, or activate the tag under Billing, Cost allocation
tags.

## Fixes since the run

The faults above are fixed on the branch `fix/real-aws-sandbox-faults`, one commit each; none of the fixes has been
deployed to the sandbox yet, so each is proven on the fakes and the emulator only until the next real run.

- **The front door reaches the guard.** `lambdart` proxies a front door request (payload 2.0 from an `execute-api`
  domain) to the guard under the function address's header, key and caller-address rules, so `POST /api/runs`
  without a key gets the guard's 401. An event no handler knows is an invocation error (`Baori.UnknownEvent`); only
  the driver's warm-up ping keeps the fixed answer.
- **WebSocket connections are answered.** `$connect` gets 200, `$default` reaches the broadcaster's message route
  with the connection id from the event, and `$disconnect` gets 200, so API Gateway no longer refuses every connection
  with 502 (TD-01M86VNJ400XH15GRSK9YDB4FV). A4 is ready to measure again.
- **Scheduler wakes reach the guard.** A wake in the shape the wakes driver writes is handed to the guard's
  `guard wake` command with the invocation's time left; a wake the guard does not handle is `Baori.WakeFailed`, so the
  scheduler retries it. With the front door and WebSockets fixed, this closes TD-01M87HTKWDEX570Y91D63Y8EPY.
- **`baori deploy --target aws` works from the CLI.** `--credentials` passes through as `env` or `env:<PREFIX>`,
  `--account` and `--region` exist and reach the Go command, and `--state` with `--target aws` is refused by name
  (TD-01M87HTMACH6NQG3H7T7JRXY6X).
- **One signature format, and an honest error.** The cosign bundle is the one format for build, ship, deploy,
  `imagesig` and the sandbox setup, which now signs with `sign-blob --bundle` and so works on cosign 3.1 without
  `--new-bundle-format=false`; a plain base64 signature made earlier still verifies. A failed check names the check
  (TD-01M87HTMR7E7NW8XV6ZTKWDP0T).
- **The estimate says whose prices it uses, rounded.** Every region is still priced at the us-east-1 list prices, and
  the estimate line now says so; the monthly figure is rounded to the cent in the estimate itself, so the JSON reads
  3.6, not 3.6033399999999998 (TD-01M87HTN6ACA9V37RCN3RD8VRE).
- **The tooling's three first-run failures are fixed.** Setup retries `iam create-role` on `MalformedPolicyDocument:
Invalid principal` for about a minute, printing the attempts and the wait; `--ca-file` adds a proxy's CA to the
  image build's golang and amazonlinux stages only; signing writes a bundle, which cosign 3.1 accepts offline; and
  teardown deletes an unassigned virtual MFA device named with the sandbox prefix, leaving any assigned device or one
  it did not name (TD-01M87576FMQ5Y9MSPS83WAYSVV).
- **The real-AWS suite runs are kept, and sandbox names are unique.** `TestSandboxFrontDeskConformance` (a DynamoDB table
  per test) and `TestSandboxStoreConformance` (a database per test, made and dropped through `execute-statement` on
  the `postgres` database, the store opened on the endpoint the region gives) are committed under the `awssandbox` tag
  and join the nightly list; each table and database is removed in `t.Cleanup`, even when the test fails.
  `drivertest.Run` is left out: its setup counts every change and output through seams a real deploy does not have. The
  sandbox company name now carries a random suffix after the time to the second, so two `go test` processes no longer
  collide on one bucket (TD-01M87HTNKK4EHXD9PHTH5VQF41).
- **A2: the resume budget is 60 s and configurable.** The owner chose (D-01M87K252XY0RW5CVXAG9S6VNJ) to make the
  Data API resume budget a store setting: 60 s by default, set by the dataapi connection's `resumeBudgetSeconds`, a
  positive whole number with no upper bound, checked when the guard starts. The four samples, 15.9, 18.7, 19.8 and
  32.7 s, now sit well inside the default.

## The re-run after the fixes, 25 November 2026

With pull request 73 merged (`main` at 9e4bd8a6), the same sandbox was set up again with
`scripts/aws-sandbox.mjs setup --image-tag sandbox-2 --ca-file <proxy CA>`, run as the account's root user. Setup ran
end to end with no hand step: it built the image behind the proxy with the CA in the build stages only, signed it as
a cosign bundle on cosign 3.1, and needed no IAM retry this time. Every test below ran as `sandbox-deployer`, which
holds the scoped policy and the harness-only policy, reached with the operator's key and one MFA code.

| Item or check                                  | Result                                                                                                                                                                                           |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A1 `TestSandboxColdStart`                      | Passed. Cold start 5.2 s, warm 65 ms                                                                                                                                                             |
| A2 `TestSandboxAuroraResume`                   | Passed. 18.8 s from a paused cluster, inside the 60 s default budget                                                                                                                             |
| A3 `TestSandboxConcurrency`                    | Passed. Limit 400, all unreserved; one provisioned copy accepted in 279 ms                                                                                                                       |
| A4 `TestSandboxWebSocketLimits`                | Measured. Largest frame 32,644 bytes kept and 32,899 refused with 1009; an idle connection closed after 10 min with 1001; a connection kept alive every 5 min closed after 2 h with 1001. Passed |
| A5 `TestSandboxLifecycleTiming`                | Passed. The rule was written as the deployer                                                                                                                                                     |
| A7 `TestSandboxSchedulerLateness`              | The wake armed for 14:23:54 UTC reached the guard at 14:23:59, 5 s late; the guard then refused it (TD-01M88GCXZ9Q57DQG6J1SAF66VR), and the scheduler retried after about 60 s and 110 s         |
| `TestSandboxStoreConformance`                  | Passed: 36 of 37 in the run, and case 41 (paging) passed twice when run again after one transport error (TD-01M89KN0WFZ4SHPYFSXXE0K889)                                                          |
| `TestSandboxFrontDeskConformance`              | Every case refused: the deployer has no DynamoDB item rights (TD-01M89KMZY6HVWTKS0RRNAEDSKZ)                                                                                                     |
| `baori deploy --target aws` from the CLI       | Deployed; `--estimate` answered; `--state` was refused by name                                                                                                                                   |
| The deployed front door                        | `POST /api/runs` and `GET /api/runs` without a key: 401 from the guard; an unknown path: the guard's 404; `GET /`: 503 with a developer message (TD-01M89KN1B5E2PFQKC2114GM69W)                  |
| A WebSocket upgrade on the deployed socket API | 101 Switching Protocols; the function answered `$connect` in 1.3 ms                                                                                                                              |
| `scripts/aws-sandbox.mjs sweep` as the sweeper | Deleted five finished environments' tables, buckets and secrets; skipped the suite's own tables (TD-01M89KN0D8HCX792GX3HDX5YEK)                                                                  |

So the high faults of 24 November are fixed on real AWS: the front door, WebSocket connections and the CLI deploy
work, and wakes reach the guard. A wake still does no work on the stock image, which keeps its store in memory, and
the front desk suite cannot run as the deployer until the harness policy grants item rights. The first A4 attempt was
refused with 403 at its first dial, most likely while the new WebSocket stage was still being made live; the run
again connected at once.

The environment the CLI deploy made (`baori-zzcli-production-*`) was removed by hand, and the 11 tables the front desk
suite could not drop were deleted by hand as administrator.

## Still to run: the measures over many samples

The runs above are single samples, or a few. These measures are built and wait for the owner's run in a sandbox account,
with `node scripts/aws-sandbox.mjs setup` run again first, as the harness-only policy grew. This page gets their numbers
from that run and from nowhere else.

| Measure                                                                                                                   | Sandbox test                        | State              |
| ------------------------------------------------------------------------------------------------------------------------- | ----------------------------------- | ------------------ |
| The largest statement parameter the Data API takes and the largest answer it gives                                        | `TestSandboxDataAPILimits`          | Built, not run yet |
| How often the store of one run calls the Data API, and in how many billed parts, to be priced with the account's own bill | `TestSandboxDataAPICallsPerRun`     | Built, not run yet |
| Cold and warm start as p50 and p95 over many samples                                                                      | `TestSandboxColdAndWarmPercentiles` | Built, not run yet |
| Provisioned copies: how long until they are ready, and calls at once within and past their number                         | `TestSandboxWarmCopiesUnderLoad`    | Built, not run yet |
| How long after its due time an object goes, which needs a run on each of several days                                     | `TestSandboxObjectExpiry`           | Built, not run yet |
| How late a repeating schedule starts the function, as p50 and p95                                                         | `TestSandboxCronLateness`           | Built, not run yet |
