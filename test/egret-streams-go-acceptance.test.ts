import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const server = (name: string): string => `internal/server/${name}`
const stream = (name: string): string => `internal/stream/${name}`
const entrywait = (name: string): string => `internal/entrywait/${name}`
const websocket = 'internal/drivers/aws/broadcast/TestAPIGatewayWebSocketPassesTheConformanceKit'

// @obligation AC-70
void test(
  'AC-70: an entry call whose run passes the 25 s wait cap gets 202 with runId and follow links',
  goProof(
    entrywait('TestTD01M75WA7RBAc36TheCapIsTwentyFiveSecondsByDefaultAndSixtyAtMost'),
    server('TestAcceptedCarriesFollowLinks'),
  ),
)

// @obligation AC-71
void test(
  'AC-71: one slow run called through all four modes gives each caller an answer, event or follow link, and none times out silently',
  goProof(server('TestNoCallerTimesOutSilently')),
)

// @obligation AC-72
void test(
  'AC-72: an idle run stream sends heartbeats under 10 minutes and stays open',
  goProof(server('TestHeartbeatUnderTenMinutes')),
)

// @obligation AC-73
void test(
  'AC-73: on SSE, Pusher and API Gateway WebSocket the heartbeat is below the idle limit and the stream stays open',
  goProof(
    websocket,
    server('TestSSEPassesTheConformanceKit'),
    stream('pusher/TestPusherPassesTheConformanceKit'),
    stream('streamtest/TestIdleStreamStaysOpen'),
  ),
)

// @obligation AC-74
void test(
  'AC-74: an MCP client on tasks completes through the status card and an older client gets the accepted answer',
  goProof('internal/mcp/TestTasksAndFallback'),
)

// @obligation AC-75
void test(
  'AC-75: Pusher and API Gateway WebSocket forward model text in batches, never one message per token',
  goProof(stream('pusher/TestForwardsBatches'), stream('relay/TestTextIsForwardedInWholeBatches')),
)

// @obligation AC-76
void test(
  'AC-76: an event body over 8192 bytes is sent as the frozen reference shape and the href serves the body',
  goProof(
    'internal/events/TestOversizedEventSentAsReference',
    server('TestSSEPassesTheConformanceKit'),
  ),
)

// @obligation AC-77
void test(
  'AC-77: a caller without permission on a run is refused the private channel auth and the reference fetch',
  goProof(
    stream('pusher/TestPrivateChannelAuthPerRun'),
    stream('refs/TestRefFetchChecksPermission'),
  ),
)

// @obligation AC-80
void test(
  'AC-80: a client resuming from seq 0 on a run with 5,000 events reads them in pages of 500',
  goProof(server('TestResumeReadsBoundedPages'), stream('pages/TestPagesOf500')),
)

// @obligation AC-81
void test(
  'AC-81: resume, heartbeat and the reference rule pass identically on SSE, Pusher and API Gateway WebSocket',
  goProof(
    websocket,
    server('TestSSEPassesTheConformanceKit'),
    stream('pusher/TestPusherPassesTheConformanceKit'),
    stream('streamtest/TestTheKitPassesTheSmallestDriver'),
  ),
)

// @obligation AC-82
void test(
  'AC-82: each caller mode ends on an answer or a follow or status link, never an empty wait',
  goProof(
    entrywait('TestAnAnswerNeverLeavesAnEmptyWait'),
    server('TestEveryModeEndsOnAVisibleOutcome'),
  ),
)
