# @baori/stream-client

Follow a Baori run live over the built-in SSE stream, the Pusher protocol (Reverb, Pusher, Soketi) or API Gateway
WebSocket. Each event is shown once in seq order, a quiet, closed or gapped stream reconnects from the last seq, and a
body the runtime sent as a reference is fetched from its href.

```ts
import { StreamClient, sseDriver } from '@baori/stream-client'

const client = new StreamClient({
  driver: sseDriver({ base: 'https://agents.example.com', runId, headers: { authorization } }),
  onEvent: (event) => show(event),
})
client.start()
```

See [the stream drivers page](../../docs/drivers/streams.md) for the rules every driver keeps.

## Install

```sh
npm install @baori/stream-client
```
