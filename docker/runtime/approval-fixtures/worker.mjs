// The worker of the approval fixture, for tests only. Mount it over /var/task/worker.mjs of the runtime image and the
// guard can run plans/refund-approval.json: it answers /condition from the check the plan states, /map with the
// refund's input, /execute with the amount it was told to refund, and /output with the agent's answer. No money moves
// and nothing leaves the container.
//
// It listens on the loopback, on BAORI_WORKER_PORT (4318 when unset), as the image's own worker does.
import { readFileSync } from 'node:fs'
import http from 'node:http'
import process from 'node:process'

const port = Number(process.env.BAORI_WORKER_PORT || 4318)

const plan = JSON.parse(readFileSync('/var/task/plans/refund-approval.json', 'utf8'))

/** An approval of this plan is asked when the refund's amount is over the value its check states. */
const isOver = ({ path, context }) =>
  context.input.amount > plan.steps.find(({ id }) => id === path).condition.check.value

const refundInput = ({ context }) => ({
  orderId: context.input.orderId,
  amount: context.largeRefund?.amount ?? context.input.amount,
})

/** A Map holds these paths alone, and no name that every object inherits. */
const answers = new Map([
  ['/health', () => ({ ok: true })],
  ['/condition', (asked) => ({ result: isOver(asked) })],
  ['/map', (asked) => ({ input: refundInput(asked) })],
  ['/execute', ({ input }) => ({ output: { ok: true, amount: input.amount } })],
  ['/output', ({ context }) => ({ output: context.refund })],
])

const bodyOf = async (request) => {
  let text = ''
  for await (const chunk of request) text += chunk
  return text === '' ? {} : JSON.parse(text)
}

const send = (response, status, body) => {
  response.writeHead(status, { 'Content-Type': 'application/json' })
  response.end(JSON.stringify(body))
}

const answer = async (request, response) => {
  if (request.url === '/version') {
    response.writeHead(200, { 'Content-Type': 'text/plain' })
    response.end(process.version)
    return
  }
  const said = answers.get(request.url)
  if (typeof said !== 'function')
    send(response, 404, { error: `the fixture does not answer ${request.url}` })
  else send(response, 200, said(await bodyOf(request)))
}

http
  .createServer((request, response) => {
    answer(request, response).catch((error) => {
      send(response, 500, { error: String(error) })
    })
  })
  .listen(port, '127.0.0.1', () => {
    process.stderr.write(`fixture worker listening on 127.0.0.1:${String(port)}\n`)
  })
