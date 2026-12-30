# Approval fixture

A refund agent that asks people before it pays, for tests of the approval flow on the real runtime image. It is a test
fixture: nothing here is copied into the image, and no money moves.

| File                         | What it is                                                                                      |
| ---------------------------- | ----------------------------------------------------------------------------------------------- |
| `plans/refund-approval.json` | The plan: over 100 the support lead approves and may lower the amount; over 1,000 two people do |
| `entries.json`               | The one route that lets a key start the agent                                                   |
| `worker.mjs`                 | The worker: answers the conditions, the refund's input and the refund itself                    |
| `approvers.json`             | Maya in finance, Sara and Tomas as support leads, with made-up subjects                         |
| `render.mjs`                 | Writes an approvers file with the subjects of your own test people                              |

## Use your own people

```sh
node docker/runtime/approval-fixtures/render.mjs /tmp/approvers.json maya=<subject> sara=<subject> tomas=<subject>
```

Each subject is the id your sign-in gives that person, never an email. The script refuses a missing subject, two equal
ones and one with an `@`. The guard reads the file as it reads any approvers file; it takes no subject from its
environment.

## Run it

Mount the files over the image's own and start it as a server:

```sh
cd docker/runtime/approval-fixtures
docker run --rm --entrypoint /var/task/bootstrap \
  -v "$PWD/worker.mjs:/var/task/worker.mjs:ro" \
  -v "$PWD/plans:/var/task/plans:ro" \
  -v "$PWD/entries.json:/var/task/entries.json:ro" \
  -v /tmp/approvers.json:/fixture/approvers.json:ro \
  baori-runtime serve --approvers /fixture/approvers.json
```

## What to expect

- **140**: the support lead approves. Approved as 120, it pays 120.
- **1,200**: the support lead approves the amount, then the support lead and finance both approve. One person alone never
  gets it paid.
- **Refused**: the person who started the refund, and the same person answering an approval twice.
- **Sign-in**: with no console sign-in configured there is no step-up. On fakes a name typed on the guard's own machine
  answers. In live mode nobody can answer until a person signs in.

The proofs are `runtime/cmd/guard/fd03_dockerproofs_test.go` and `test/fd03-approval-fixture.test.ts`.
