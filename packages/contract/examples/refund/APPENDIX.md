# Low-level design appendix: the refund example

This is the dated 2 November snapshot; where it differs from `plan.json` and `events.jsonl`, those files win.

Prepared: 2 November 2026. The hand-written example of each contract document for the refund agent (decision 34), as referenced by "Low-level design, first slice (2 Nov 2026)". These three files validate against the schemas, and the plan is the target the SDK's compiled output must equal byte for byte (the honesty test).

## 1. agent.yaml

```yaml
# yaml-language-server: $schema=https://baori.ai/schema/agent.json
# Refund agent for Acme Shop. Owner: the support team.
name: refund
version: 1.0.0
description: Handles refund requests from support tickets.
status: built
owner:
  team: support
  person: sara@acme.example
  alerts: slack:#support-ai

job: Decide whether a ticket is a refund request, check it, and issue the refund with a reply.
users: [support agents, customers]
success:
  - A clear refund request for a delivered order is refunded and answered without a person.
  - A refund over 100 EUR waits for the support lead.
  - A refund over 1000 EUR waits for two people.
never:
  - Refund an order that is not marked delivered.
  - Send customer data to any address not listed here.
risk: medium                      # low | medium | high
riskDrivers: [moves money, reads personal data]

entry: [http, mcp, webhook:zendesk]

input: Ticket                     # exported from the agent's code
output: RefundResult

tools:
  lookup-order:
    access: read
    service: shop
    hosts: [api.acme-shop.example]
  lookup-customer:
    access: read
    service: shop
    hosts: [api.acme-shop.example]
  issue-refund:
    access: write
    service: payments
    hosts: [api.payments.example]
    risk: high
    approval: largeRefund          # must pass before this tool runs

steps:
  classify-ticket: cheap
  draft-refund-reply:
    model: strong
    skill: writing-refund-replies@1.0.0

agents: [fraud-check]

models:
  cheap: anthropic:claude-haiku-4-5
  strong: anthropic:claude-sonnet-4-5

data:
  in: [personal]
  out: [internal]
  region: eu
  retention: 90d

budget:
  run: { money: { amount: 0.05, currency: EUR }, steps: 20, time: 2d }
  month: { money: { amount: 200, currency: EUR } }

approvals:
  largeRefund:
    approvers: [support-lead]
    channels: [email]
    canChange: [amount]
    remindAfter: 4h
    escalateAfter: 1d
    escalateTo: [support-manager]
    timeout: 2d
  fourEyes:
    approvers: [support-lead, finance]
    count: 2
    channels: [email]
    timeout: 2d

notifications:
  refund-issued:
    channels: [slack:#support]
    dataClasses: [internal]

secrets: [SHOP_TOKEN, PAYMENTS_KEY]

evals:
  reliability: 0.9
  cases: evals/refund

compliance:
  interactsWithPeople: true
  aiDisclosure: true
```

## 2. The compiled plan (plan.json)

```json
{
  "plan": 1,
  "agent": "refund",
  "namespace": "com.acme",
  "module": "support",
  "version": "1.0.0",
  "title": "Refund",
  "risk": "medium",
  "input": {
    "type": "object",
    "properties": {
      "id": { "type": "string" },
      "subject": { "type": "string", "untrusted": true },
      "body": { "type": "string", "dataClass": "personal", "untrusted": true },
      "orderId": { "type": "string" },
      "customerId": { "type": "string" }
    },
    "required": ["id", "subject", "body", "orderId", "customerId"],
    "additionalProperties": false
  },
  "output": {
    "type": "object",
    "properties": {
      "refunded": { "type": "boolean" },
      "amount": { "type": "number" },
      "reply": { "type": "string" }
    },
    "required": ["refunded", "amount", "reply"],
    "additionalProperties": false
  },
  "outputReads": ["refund.amount", "refund.ok", "reply.text"],
  "budget": {
    "run": { "money": { "amount": 0.05, "currency": "EUR" }, "steps": 20, "time": "2d" },
    "month": { "money": { "amount": 200, "currency": "EUR" } }
  },
  "steps": [
    {
      "id": "type",
      "kind": "ai",
      "title": "Classify ticket",
      "step": "classify-ticket",
      "model": "cheap",
      "prompt": "prompts/classify-ticket.md",
      "reads": ["input.subject", "input.body"],
      "input": {
        "type": "object",
        "properties": {
          "subject": { "type": "string" },
          "body": { "type": "string", "dataClass": "personal" }
        },
        "required": ["subject", "body"],
        "additionalProperties": false
      },
      "output": {
        "type": "object",
        "properties": {
          "type": { "type": "string", "enum": ["refund", "question", "complaint"] }
        },
        "required": ["type"],
        "additionalProperties": false
      }
    },
    {
      "id": "isRefund",
      "kind": "gate",
      "title": "Only refunds",
      "reads": ["type.type"],
      "otherwise": { "action": "handover", "to": "support" }
    },
    {
      "id": "lookups",
      "kind": "parallel",
      "steps": [
        {
          "id": "order",
          "kind": "tool",
          "title": "Look up order",
          "tool": "lookup-order",
          "service": "shop",
          "access": "read",
          "hosts": ["api.acme-shop.example"],
          "reads": ["input.orderId"],
          "retry": { "tries": 3, "backoff": [1, 5], "timeout": "10s" },
          "connect": { "tries": 5, "backoff": [1, 2, 5, 10], "timeout": "5s" },
          "input": {
            "type": "object",
            "properties": { "id": { "type": "string" } },
            "required": ["id"],
            "additionalProperties": false
          },
          "output": {
            "type": "object",
            "properties": {
              "id": { "type": "string" },
              "total": { "type": "number" },
              "currency": { "type": "string" },
              "status": { "type": "string", "enum": ["placed", "shipped", "delivered", "returned"] }
            },
            "required": ["id", "total", "currency", "status"],
            "additionalProperties": false
          }
        },
        {
          "id": "customer",
          "kind": "tool",
          "title": "Look up customer",
          "tool": "lookup-customer",
          "service": "shop",
          "access": "read",
          "hosts": ["api.acme-shop.example"],
          "reads": ["input.customerId"],
          "retry": { "tries": 3, "backoff": [1, 5], "timeout": "10s" },
          "input": {
            "type": "object",
            "properties": { "id": { "type": "string" } },
            "required": ["id"],
            "additionalProperties": false
          },
          "output": {
            "type": "object",
            "properties": {
              "id": { "type": "string" },
              "name": { "type": "string", "dataClass": "personal" },
              "email": { "type": "string", "dataClass": "personal" },
              "since": { "type": "string" }
            },
            "required": ["id", "name", "email", "since"],
            "additionalProperties": false
          }
        }
      ]
    },
    {
      "id": "fraud",
      "kind": "agent",
      "title": "Fraud check",
      "agent": "fraud-check",
      "reads": ["customer.id", "order.total"],
      "plan": {
        "plan": 1,
        "agent": "fraud-check",
        "version": "1.0.0",
        "title": "Fraud check",
        "risk": "low",
        "input": {
          "type": "object",
          "properties": {
            "customerId": { "type": "string" },
            "amount": { "type": "number" }
          },
          "required": ["customerId", "amount"],
          "additionalProperties": false
        },
        "output": {
          "type": "object",
          "properties": {
            "ok": { "type": "boolean" },
            "score": { "type": "number" },
            "reason": { "type": "string" }
          },
          "required": ["ok", "score", "reason"],
          "additionalProperties": false
        },
        "outputReads": ["verdict.ok", "verdict.reason", "verdict.score"],
        "steps": [
          {
            "id": "history",
            "kind": "tool",
            "title": "Recent refunds",
            "tool": "recent-refunds",
            "service": "shop",
            "access": "read",
            "hosts": ["api.acme-shop.example"],
            "reads": ["input.customerId"],
            "retry": { "tries": 3, "backoff": [1, 5], "timeout": "10s" },
            "input": {
              "type": "object",
              "properties": { "customerId": { "type": "string" } },
              "required": ["customerId"],
              "additionalProperties": false
            },
            "output": {
              "type": "object",
              "properties": {
                "count": { "type": "number" },
                "total": { "type": "number" }
              },
              "required": ["count", "total"],
              "additionalProperties": false
            }
          },
          {
            "id": "verdict",
            "kind": "code",
            "title": "Score",
            "reads": ["history.count", "history.total", "input.amount"],
            "output": {
              "type": "object",
              "properties": {
                "ok": { "type": "boolean" },
                "score": { "type": "number" },
                "reason": { "type": "string" }
              },
              "required": ["ok", "score", "reason"],
              "additionalProperties": false
            }
          }
        ]
      }
    },
    {
      "id": "looksClean",
      "kind": "gate",
      "title": "Only clean cases",
      "reads": ["fraud.ok"],
      "otherwise": { "action": "handover", "to": "fraud-team" }
    },
    {
      "id": "largeRefund",
      "kind": "approval",
      "title": "Over 100 EUR",
      "when": true,
      "reads": ["order.total"],
      "approvers": ["support-lead"],
      "count": 1,
      "channels": ["email"],
      "shows": ["order.id", "order.total", "customer.name"],
      "canChange": ["amount"],
      "remindAfter": "4h",
      "escalateAfter": "1d",
      "escalateTo": ["support-manager"],
      "timeout": "2d"
    },
    {
      "id": "fourEyes",
      "kind": "approval",
      "title": "Over 1000 EUR",
      "when": true,
      "reads": ["order.total"],
      "approvers": ["support-lead", "finance"],
      "count": 2,
      "channels": ["email"],
      "shows": ["order.id", "order.total", "customer.name"],
      "timeout": "2d"
    },
    {
      "id": "refund",
      "kind": "tool",
      "title": "Issue refund",
      "tool": "issue-refund",
      "service": "payments",
      "access": "write",
      "risk": "high",
      "hosts": ["api.payments.example"],
      "reads": ["order.id", "largeRefund.change.amount"],
      "retry": { "tries": 2 },
      "idempotencyKey": ["order.id"],
      "input": {
        "type": "object",
        "properties": {
          "orderId": { "type": "string" },
          "amount": { "type": "number" }
        },
        "required": ["orderId", "amount"],
        "additionalProperties": false
      },
      "output": {
        "type": "object",
        "properties": {
          "ok": { "type": "boolean" },
          "amount": { "type": "number" },
          "reference": { "type": "string" }
        },
        "required": ["ok", "amount", "reference"],
        "additionalProperties": false
      }
    },
    {
      "id": "reply",
      "kind": "ai",
      "title": "Write the reply",
      "step": "draft-refund-reply",
      "model": "strong",
      "skill": "writing-refund-replies@1.0.0",
      "reads": ["customer.name", "order.id", "refund.amount"],
      "input": {
        "type": "object",
        "properties": {
          "name": { "type": "string", "dataClass": "personal" },
          "orderId": { "type": "string" },
          "amount": { "type": "number" }
        },
        "required": ["name", "orderId", "amount"],
        "additionalProperties": false
      },
      "output": {
        "type": "object",
        "properties": { "text": { "type": "string" } },
        "required": ["text"],
        "additionalProperties": false
      }
    },
    {
      "id": "tellTeam",
      "kind": "notify",
      "title": "Tell the team",
      "notification": "refund-issued",
      "channels": ["slack:#support"],
      "dataClasses": ["internal"],
      "reads": ["order.id", "refund.amount"]
    }
  ],
  "onFailed": { "action": "notify", "to": "slack:#support-ai" }
}
```

## 3. The event log of one run (events.jsonl)

Ticket 4812: a 140 EUR refund for order 1042, approved by email with a change to 120 EUR. One event per line.

```jsonl
{"type":"RUN_STARTED","timestamp":1793714400000,"runId":"run_01JX3K0","threadId":"ticket-4812","seq":1,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"00f067aa0ba902b7"},"agent":"refund","version":"1.0.0","mode":"fakes","entry":"http","input":{"id":"4812","subject":"Refund for order 1042","body":"I want my money back for order 1042, the jacket arrived torn.","orderId":"1042","customerId":"c-77"}}
{"type":"STEP_STARTED","timestamp":1793714400010,"runId":"run_01JX3K0","seq":2,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60001","parentSpanId":"00f067aa0ba902b7"},"stepName":"type","step":{"id":"type","path":"type","kind":"ai","title":"Classify ticket","attempt":1},"reads":["input.subject","input.body"]}
{"type":"CUSTOM","timestamp":1793714400010,"runId":"run_01JX3K0","seq":3,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60001"},"name":"data.flow","value":{"to":{"id":"type","path":"type","kind":"ai"},"reads":["input.subject","input.body"],"dataClasses":["personal"]}}
{"type":"STEP_FINISHED","timestamp":1793714400120,"runId":"run_01JX3K0","seq":4,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60001"},"stepName":"type","step":{"id":"type","path":"type","kind":"ai","title":"Classify ticket","attempt":1},"status":"done","output":{"type":"refund"},"durationMs":110,"cost":{"money":{"amount":0.0004,"currency":"EUR"},"tokensIn":310,"tokensOut":12}}
{"type":"CUSTOM","timestamp":1793714400120,"runId":"run_01JX3K0","seq":5,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"00f067aa0ba902b7"},"name":"cost.updated","value":{"step":{"id":"type","path":"type","kind":"ai"},"stepCost":{"money":{"amount":0.0004,"currency":"EUR"},"tokensIn":310,"tokensOut":12},"runTotal":{"money":{"amount":0.0004,"currency":"EUR"},"tokensIn":310,"tokensOut":12},"budget":{"money":{"amount":0.05,"currency":"EUR"},"steps":20,"time":"2d"}}}
{"type":"STEP_STARTED","timestamp":1793714400121,"runId":"run_01JX3K0","seq":6,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60002","parentSpanId":"00f067aa0ba902b7"},"stepName":"isRefund","step":{"id":"isRefund","path":"isRefund","kind":"gate","title":"Only refunds","attempt":1},"reads":["type.type"]}
{"type":"STEP_FINISHED","timestamp":1793714400122,"runId":"run_01JX3K0","seq":7,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60002"},"stepName":"isRefund","step":{"id":"isRefund","path":"isRefund","kind":"gate","title":"Only refunds","attempt":1},"status":"done","output":{"passed":true},"durationMs":1}
{"type":"STEP_STARTED","timestamp":1793714400123,"runId":"run_01JX3K0","seq":8,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60003","parentSpanId":"00f067aa0ba902b7"},"stepName":"lookups","step":{"id":"lookups","path":"lookups","kind":"parallel","attempt":1}}
{"type":"STEP_STARTED","timestamp":1793714400124,"runId":"run_01JX3K0","seq":9,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004","parentSpanId":"a1b2c3d4e5f60003"},"stepName":"lookups.order","step":{"id":"order","path":"lookups.order","kind":"tool","title":"Look up order","attempt":1},"input":{"id":"1042"},"reads":["input.orderId"]}
{"type":"STEP_STARTED","timestamp":1793714400124,"runId":"run_01JX3K0","seq":10,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005","parentSpanId":"a1b2c3d4e5f60003"},"stepName":"lookups.customer","step":{"id":"customer","path":"lookups.customer","kind":"tool","title":"Look up customer","attempt":1},"input":{"id":"c-77"},"reads":["input.customerId"]}
{"type":"TOOL_CALL_START","timestamp":1793714400125,"runId":"run_01JX3K0","seq":11,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004"},"toolCallId":"lookups.order#1","toolCallName":"lookup-order","step":{"id":"order","path":"lookups.order","kind":"tool"},"service":"shop","access":"read"}
{"type":"TOOL_CALL_START","timestamp":1793714400125,"runId":"run_01JX3K0","seq":12,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005"},"toolCallId":"lookups.customer#1","toolCallName":"lookup-customer","step":{"id":"customer","path":"lookups.customer","kind":"tool"},"service":"shop","access":"read"}
{"type":"TOOL_CALL_ARGS","timestamp":1793714400125,"runId":"run_01JX3K0","seq":13,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004"},"toolCallId":"lookups.order#1","delta":"{\"id\":\"1042\"}"}
{"type":"TOOL_CALL_ARGS","timestamp":1793714400125,"runId":"run_01JX3K0","seq":14,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005"},"toolCallId":"lookups.customer#1","delta":"{\"id\":\"c-77\"}"}
{"type":"TOOL_CALL_END","timestamp":1793714400126,"runId":"run_01JX3K0","seq":15,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004"},"toolCallId":"lookups.order#1"}
{"type":"TOOL_CALL_END","timestamp":1793714400126,"runId":"run_01JX3K0","seq":16,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005"},"toolCallId":"lookups.customer#1"}
{"type":"TOOL_CALL_RESULT","timestamp":1793714400180,"runId":"run_01JX3K0","seq":17,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004"},"toolCallId":"lookups.order#1","messageId":"msg_0001","role":"tool","content":"{\"id\":\"1042\",\"total\":140,\"currency\":\"EUR\",\"status\":\"delivered\"}"}
{"type":"STEP_FINISHED","timestamp":1793714400180,"runId":"run_01JX3K0","seq":18,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60004"},"stepName":"lookups.order","step":{"id":"order","path":"lookups.order","kind":"tool","title":"Look up order","attempt":1},"status":"done","output":{"id":"1042","total":140,"currency":"EUR","status":"delivered"},"durationMs":56}
{"type":"TOOL_CALL_RESULT","timestamp":1793714400190,"runId":"run_01JX3K0","seq":19,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005"},"toolCallId":"lookups.customer#1","messageId":"msg_0002","role":"tool","content":"{\"id\":\"c-77\",\"name\":\"Nadia Verhoeven\",\"email\":\"nadia@example.net\",\"since\":\"2023-04-02\"}"}
{"type":"STEP_FINISHED","timestamp":1793714400190,"runId":"run_01JX3K0","seq":20,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60005"},"stepName":"lookups.customer","step":{"id":"customer","path":"lookups.customer","kind":"tool","title":"Look up customer","attempt":1},"status":"done","output":{"id":"c-77","name":"Nadia Verhoeven","email":"nadia@example.net","since":"2023-04-02"},"durationMs":66}
{"type":"STEP_FINISHED","timestamp":1793714400191,"runId":"run_01JX3K0","seq":21,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60003"},"stepName":"lookups","step":{"id":"lookups","path":"lookups","kind":"parallel","attempt":1},"status":"done","durationMs":68}
{"type":"STEP_STARTED","timestamp":1793714400192,"runId":"run_01JX3K0","seq":22,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60006","parentSpanId":"00f067aa0ba902b7"},"stepName":"fraud","step":{"id":"fraud","path":"fraud","kind":"agent","title":"Fraud check","attempt":1},"input":{"customerId":"c-77","amount":140},"reads":["customer.id","order.total"]}
{"type":"CUSTOM","timestamp":1793714400192,"runId":"run_01JX3K0","seq":23,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60006"},"name":"agent.started","value":{"agent":"fraud-check","version":"1.0.0","step":{"id":"fraud","path":"fraud","kind":"agent"}}}
{"type":"STEP_STARTED","timestamp":1793714400193,"runId":"run_01JX3K0","seq":24,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60007","parentSpanId":"a1b2c3d4e5f60006"},"stepName":"fraud.history","step":{"id":"history","path":"fraud.history","kind":"tool","title":"Recent refunds","attempt":1},"input":{"customerId":"c-77"},"reads":["input.customerId"]}
{"type":"STEP_FINISHED","timestamp":1793714400230,"runId":"run_01JX3K0","seq":25,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60007"},"stepName":"fraud.history","step":{"id":"history","path":"fraud.history","kind":"tool","title":"Recent refunds","attempt":1},"status":"done","output":{"count":0,"total":0},"durationMs":37}
{"type":"STEP_STARTED","timestamp":1793714400231,"runId":"run_01JX3K0","seq":26,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60008","parentSpanId":"a1b2c3d4e5f60006"},"stepName":"fraud.verdict","step":{"id":"verdict","path":"fraud.verdict","kind":"code","title":"Score","attempt":1},"reads":["history.count","history.total","input.amount"]}
{"type":"STEP_FINISHED","timestamp":1793714400232,"runId":"run_01JX3K0","seq":27,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60008"},"stepName":"fraud.verdict","step":{"id":"verdict","path":"fraud.verdict","kind":"code","title":"Score","attempt":1},"status":"done","output":{"ok":true,"score":0.05,"reason":"No recent refunds"},"durationMs":1}
{"type":"CUSTOM","timestamp":1793714400233,"runId":"run_01JX3K0","seq":28,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60006"},"name":"agent.finished","value":{"agent":"fraud-check","outcome":"completed","step":{"id":"fraud","path":"fraud","kind":"agent"}}}
{"type":"STEP_FINISHED","timestamp":1793714400233,"runId":"run_01JX3K0","seq":29,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60006"},"stepName":"fraud","step":{"id":"fraud","path":"fraud","kind":"agent","title":"Fraud check","attempt":1},"status":"done","output":{"ok":true,"score":0.05,"reason":"No recent refunds"},"durationMs":41}
{"type":"STEP_STARTED","timestamp":1793714400234,"runId":"run_01JX3K0","seq":30,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60009","parentSpanId":"00f067aa0ba902b7"},"stepName":"looksClean","step":{"id":"looksClean","path":"looksClean","kind":"gate","title":"Only clean cases","attempt":1},"reads":["fraud.ok"]}
{"type":"STEP_FINISHED","timestamp":1793714400235,"runId":"run_01JX3K0","seq":31,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f60009"},"stepName":"looksClean","step":{"id":"looksClean","path":"looksClean","kind":"gate","title":"Only clean cases","attempt":1},"status":"done","output":{"passed":true},"durationMs":1}
{"type":"STEP_STARTED","timestamp":1793714400236,"runId":"run_01JX3K0","seq":32,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a","parentSpanId":"00f067aa0ba902b7"},"stepName":"largeRefund","step":{"id":"largeRefund","path":"largeRefund","kind":"approval","title":"Over 100 EUR","attempt":1},"reads":["order.total"]}
{"type":"CUSTOM","timestamp":1793714400237,"runId":"run_01JX3K0","seq":33,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a"},"name":"approval.requested","value":{"approvalId":"apr_01JX3K1","step":{"id":"largeRefund","path":"largeRefund","kind":"approval","title":"Over 100 EUR"},"approvers":["support-lead"],"count":1,"channels":["email","console"],"shows":{"order.id":"1042","order.total":140,"customer.name":"Nadia Verhoeven"},"canChange":["amount"],"expiresAt":1793887200000}}
{"type":"STEP_FINISHED","timestamp":1793714400237,"runId":"run_01JX3K0","seq":34,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a"},"stepName":"largeRefund","step":{"id":"largeRefund","path":"largeRefund","kind":"approval","title":"Over 100 EUR","attempt":1},"status":"waiting"}
{"type":"CUSTOM","timestamp":1793714460000,"runId":"run_01JX3K0","seq":35,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a"},"name":"approval.answered","value":{"approvalId":"apr_01JX3K1","decision":"approved","by":"sara@acme.example","via":"email","change":{"amount":120},"comment":"Partial refund, the jacket can be kept.","received":1,"needed":1}}
{"type":"STEP_STARTED","timestamp":1793714460001,"runId":"run_01JX3K0","seq":36,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a","parentSpanId":"00f067aa0ba902b7"},"stepName":"largeRefund","step":{"id":"largeRefund","path":"largeRefund","kind":"approval","title":"Over 100 EUR","attempt":2}}
{"type":"STEP_FINISHED","timestamp":1793714460002,"runId":"run_01JX3K0","seq":37,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000a"},"stepName":"largeRefund","step":{"id":"largeRefund","path":"largeRefund","kind":"approval","title":"Over 100 EUR","attempt":2},"status":"done","output":{"approved":true,"by":["sara@acme.example"],"change":{"amount":120},"comment":"Partial refund, the jacket can be kept."},"durationMs":59766}
{"type":"STEP_STARTED","timestamp":1793714460003,"runId":"run_01JX3K0","seq":38,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000b","parentSpanId":"00f067aa0ba902b7"},"stepName":"fourEyes","step":{"id":"fourEyes","path":"fourEyes","kind":"approval","title":"Over 1000 EUR","attempt":1},"reads":["order.total"]}
{"type":"STEP_FINISHED","timestamp":1793714460004,"runId":"run_01JX3K0","seq":39,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000b"},"stepName":"fourEyes","step":{"id":"fourEyes","path":"fourEyes","kind":"approval","title":"Over 1000 EUR","attempt":1},"status":"skipped","output":{"approved":true,"skipped":true},"durationMs":1}
{"type":"STEP_STARTED","timestamp":1793714460005,"runId":"run_01JX3K0","seq":40,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c","parentSpanId":"00f067aa0ba902b7"},"stepName":"refund","step":{"id":"refund","path":"refund","kind":"tool","title":"Issue refund","attempt":1},"input":{"orderId":"1042","amount":120},"reads":["order.id","largeRefund.change.amount"]}
{"type":"TOOL_CALL_START","timestamp":1793714460005,"runId":"run_01JX3K0","seq":41,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c"},"toolCallId":"refund#1","toolCallName":"issue-refund","step":{"id":"refund","path":"refund","kind":"tool"},"service":"payments","access":"write"}
{"type":"TOOL_CALL_ARGS","timestamp":1793714460005,"runId":"run_01JX3K0","seq":42,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c"},"toolCallId":"refund#1","delta":"{\"orderId\":\"1042\",\"amount\":120}"}
{"type":"TOOL_CALL_END","timestamp":1793714460006,"runId":"run_01JX3K0","seq":43,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c"},"toolCallId":"refund#1"}
{"type":"TOOL_CALL_RESULT","timestamp":1793714460090,"runId":"run_01JX3K0","seq":44,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c"},"toolCallId":"refund#1","messageId":"msg_0003","role":"tool","content":"{\"ok\":true,\"amount\":120,\"reference\":\"re_8Qz\"}"}
{"type":"STEP_FINISHED","timestamp":1793714460090,"runId":"run_01JX3K0","seq":45,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000c"},"stepName":"refund","step":{"id":"refund","path":"refund","kind":"tool","title":"Issue refund","attempt":1},"status":"done","output":{"ok":true,"amount":120,"reference":"re_8Qz"},"durationMs":85}
{"type":"STEP_STARTED","timestamp":1793714460091,"runId":"run_01JX3K0","seq":46,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000d","parentSpanId":"00f067aa0ba902b7"},"stepName":"reply","step":{"id":"reply","path":"reply","kind":"ai","title":"Write the reply","attempt":1},"reads":["customer.name","order.id","refund.amount"]}
{"type":"STEP_FINISHED","timestamp":1793714460900,"runId":"run_01JX3K0","seq":47,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000d"},"stepName":"reply","step":{"id":"reply","path":"reply","kind":"ai","title":"Write the reply","attempt":1},"status":"done","output":{"text":"Hi Nadia, we are sorry about the torn jacket. A refund of 120 EUR for order 1042 is on its way."},"durationMs":809,"cost":{"money":{"amount":0.0031,"currency":"EUR"},"tokensIn":820,"tokensOut":64}}
{"type":"CUSTOM","timestamp":1793714460900,"runId":"run_01JX3K0","seq":48,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"00f067aa0ba902b7"},"name":"cost.updated","value":{"step":{"id":"reply","path":"reply","kind":"ai"},"stepCost":{"money":{"amount":0.0031,"currency":"EUR"},"tokensIn":820,"tokensOut":64},"runTotal":{"money":{"amount":0.0035,"currency":"EUR"},"tokensIn":1130,"tokensOut":76},"budget":{"money":{"amount":0.05,"currency":"EUR"},"steps":20,"time":"2d"}}}
{"type":"STEP_STARTED","timestamp":1793714460901,"runId":"run_01JX3K0","seq":49,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000e","parentSpanId":"00f067aa0ba902b7"},"stepName":"tellTeam","step":{"id":"tellTeam","path":"tellTeam","kind":"notify","title":"Tell the team","attempt":1},"reads":["order.id","refund.amount"]}
{"type":"CUSTOM","timestamp":1793714460905,"runId":"run_01JX3K0","seq":50,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000e"},"name":"notify.sent","value":{"step":{"id":"tellTeam","path":"tellTeam","kind":"notify"},"channel":"slack","to":"#support","preview":"Refunded 120 EUR on order 1042","outbox":true}}
{"type":"STEP_FINISHED","timestamp":1793714460906,"runId":"run_01JX3K0","seq":51,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"a1b2c3d4e5f6000e"},"stepName":"tellTeam","step":{"id":"tellTeam","path":"tellTeam","kind":"notify","title":"Tell the team","attempt":1},"status":"done","output":{"sent":["slack:#support"]},"durationMs":5}
{"type":"RUN_FINISHED","timestamp":1793714460910,"runId":"run_01JX3K0","threadId":"ticket-4812","seq":52,"trace":{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"00f067aa0ba902b7"},"outcome":"completed","result":{"refunded":true,"amount":120,"reply":"Hi Nadia, we are sorry about the torn jacket. A refund of 120 EUR for order 1042 is on its way."},"cost":{"money":{"amount":0.0035,"currency":"EUR"},"tokensIn":1130,"tokensOut":76},"durationMs":60910}
```
