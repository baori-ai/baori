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

A refund is started with a key, so write a keys file that knows the hash of one test key first. Then mount the files over
the image's own and start it as a server:

```sh
node -p "JSON.stringify({ keys: [{ name: 'tomas', hash: crypto.hash('sha256', 'a-test-key'), permissions: ['operator'] }] })" > /tmp/keys.json
cd docker/runtime/approval-fixtures
docker run --rm --name refund-desk --entrypoint /var/task/bootstrap \
  -v "$PWD/worker.mjs:/var/task/worker.mjs:ro" \
  -v "$PWD/plans:/var/task/plans:ro" \
  -v "$PWD/entries.json:/var/task/entries.json:ro" \
  -v /tmp/approvers.json:/fixture/approvers.json:ro \
  -v /tmp/keys.json:/fixture/keys.json:ro \
  baori-runtime serve --approvers /fixture/approvers.json --keys /fixture/keys.json
```

In a second terminal, start a refund of 140 as Tomas and approve it as Sara for 120. An answer with a typed name counts
on the guard's own machine only, so the calls run inside the container:

```sh
docker exec refund-desk /var/task/node --input-type=module -e '
const ask = async (method, route, body) =>
  (await fetch("http://127.0.0.1:4317" + route, {
    method, body: JSON.stringify(body),
    headers: { authorization: "Bearer a-test-key", "content-type": "application/json" },
  })).json()
const { runId } = await ask("POST", "/api/runs", { agent: "refund", input: { orderId: "A1", amount: 140 } })
await new Promise((done) => setTimeout(done, 1000))
const { approvals } = await ask("GET", "/api/approvals")
const change = { decision: "approved", revision: 1, by: "sara", change: { amount: 120 } }
console.log(await ask("POST", "/api/approvals/" + approvals[0].id, change))
await new Promise((done) => setTimeout(done, 1000))
console.log(JSON.stringify((await ask("GET", "/api/runs/" + runId)).steps))
'
```

The last line shows the refund step with 120.

## What to expect

- **140**: the support lead approves. Approved as 120, it pays 120.
- **1,200**: the support lead approves the amount, then the support lead and finance both approve. One person alone never
  gets it paid.
- **Refused**: the person who started the refund, and the same person answering an approval twice.
- **Sign-in**: with no console sign-in configured there is no step-up. On fakes a name typed on the guard's own machine
  answers. In live mode nobody can answer until a person signs in.

The proofs are `runtime/cmd/guard/fd03_dockerproofs_test.go` and `test/fd03-approval-fixture.test.ts`.
