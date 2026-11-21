# Live updates: the stream drivers

A run's events reach a viewer through one of three drivers, all behind the one seam `stream.Broadcaster`
(`runtime/internal/stream`): the built-in SSE stream, the Pusher protocol (Reverb, Pusher and Soketi alike) and API
Gateway WebSocket. Every driver keeps the hub's seq unchanged, and all three pass the one conformance test in
`runtime/internal/stream/streamtest`: resume from the last seq, a heartbeat below the driver's idle limit, and the
reference rule.

## The rules every driver keeps

- Resume from the last seq. A reconnecting viewer reads history from the run database in pages of 500 events
  (`runtime/internal/stream/pages`), never the whole run at once. A store that reads a page itself implements
  `EventsPage(runID, from, limit)`; any other store is read and held to one page.
- Heartbeats below the idle limit. SSE sends `: heartbeat` every 5 minutes against a 10 minute idle limit; API Gateway
  WebSocket posts a heartbeat every 5 minutes against its 10 minute idle limit; the Pusher protocol driver beats at the
  activity timeout (120 seconds by default), below the activity timeout and the 30 second pong wait. A heartbeat carries
  no seq.
- Model text in batches. The relay (`runtime/internal/stream/relay`) gathers model text for 100 ms and forwards each
  batch whole, so a batch spans 100 to 200 ms and no driver sends one message per token.
- References, never content, for a body over 8192 bytes (`stream.MaxInline`, below the Pusher 10 KB and WebSocket
  32 KB limits). The event carries `ref` with `{href, bytes, sha256, mediaType}`; `href` is
  `/api/runs/{runId}/refs/{sha256}`, served by `runtime/internal/stream/refs` behind the same run permission check as
  the event stream.
- Channel permission. A Pusher private channel `private-run-{runId}` is signed by the runtime with the app secret at
  `POST /api/streams/pusher/auth`, only for a caller that may read the run. An API Gateway WebSocket connection
  subscribes with a ticket from `POST /api/streams/websocket/ticket`, signed for a caller that may read the run.

## SSE

`GET /api/runs/{runId}/events?from=N` (or `Last-Event-ID`) replays from N in pages and then follows the run live. It is
the default; no setting is needed.

## Pusher protocol

`runtime/internal/stream/pusher` publishes each event with the HMAC-signed HTTP events call on the run's private
channel as `baori.event`, and heartbeats as `baori.heartbeat`. The data is `{run, seq, type, body}`. The Pusher
protocol does not replay, so the client reads what it missed from the event stream and drops duplicates by seq. The
proof against a real server is `TestSoketi` under the `dockerproofs` tag, with `docker/compose.streams.yaml`.

## API Gateway WebSocket

`runtime/internal/drivers/aws/broadcast` posts each event to every subscribed connection with post-to-connection,
signed with Signature Version 4 through the endpoint seam. The WebSocket API's integration posts each route message to
`POST /api/streams/websocket/messages` with the connection id in `X-Baori-Connection-Id`: `subscribe` with the ticket
and the seq to resume from registers the connection and replays from that seq in pages; anything else leaves. A
connection API Gateway says is gone is forgotten. API Gateway closes every connection at 2 hours; the client reconnects
and resumes from its last seq with no gap or duplicate shown.

## The client

`@baori/stream-client` (`packages/stream-client`) follows a run over any of the three: `sseDriver`, `pusherDriver` and
`websocketDriver`. `StreamClient` shows each event once in seq order, watches for a heartbeat within the driver's idle
limit, and reconnects from the last seq shown on a quiet, closed or gapped stream. `resolve` fetches a referenced body
from its href.

## Callers who wait (B25)

- Rule 1: a caller that sends `Prefer: wait=<seconds>` waits at most 25 seconds, below the API Gateway HTTP cut at 30
  seconds.
- Rule 2: one long answer is followed on the event stream, which stays open with heartbeats until the run ends.
- Rule 3: an MCP client on `2025-11-25` calls a slow tool as a task and reads its status card from the front desk; a
  client on `2025-06-18` gets the run id and its follow links.
- Rule 4: every `202` carries `{runId, follow: {status, events}}`.

No caller ever times out silently: `TestNoCallerTimesOutSilently` runs one slow run through all four modes.
