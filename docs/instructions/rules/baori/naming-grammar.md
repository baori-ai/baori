# The naming grammar

A flow reads like a paragraph and a class name reads like the words you would say. The base class already says what a thing is, so names carry no prefix or suffix. These rules are preached, not blocked: the scripts warn, the make commands suggest, the docs teach.

<!-- trigger: packages/**, examples/**, app/**, agents/**, steps/**, tools/**, approvals/**, notifications/**, events/** -->

- A class that extends `Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Event` or `Agent` MUST NOT end in `Tool`, `Step`, `Approval`, `Notification`, `Event`, `Agent`, `Service`, `Handler`, `Manager`, `Helper`, `Processor` or `Impl`. <!-- @rule RL-36d9 -->
- A class that extends `Memory` or `Knowledge` is named as a noun for what is kept: `CustomerNotes`, `Policies`. It MUST NOT end in `Memory` or `Knowledge`: not `CustomerMemory`, not `PolicyKnowledge`. <!-- @rule RL-475f -->
- A tool, AI step or code step is named verb plus object, imperative: `LookupOrder`, `ClassifyTicket`, `IssueRefund`. Not `OrderLookup`, `Classifier`, `RefundHandler`. <!-- @rule RL-0ade -->
- An agent is named for the matter it handles, a noun: `Refund`, `Complaint`, `OrderStatus`. A sub-agent that does one job keeps the verb form: `FraudCheck`, `GatherFacts`. <!-- @rule RL-3dd9 -->
- An approval is named for the decision being asked: `LargeRefund`, `FourEyes`. A notification or an event is named for what happened, past tense: `RefundIssued`, `CustomerReplied`. <!-- @rule RL-972b -->
- A step's key is a noun for its result: `order`, `customer`, `facts`, `risk`. Not `lookupOrderResult`, `data`, `res`. <!-- @rule RL-6c84 -->
- Names in `agent.yaml` are the class name in kebab-case: `lookup-order`, `classify-ticket`, `refund-issued`. <!-- @rule RL-0527 -->
- Durations in a flow are written with the time verbs (`.withinDays(2)`, `.afterMinutes(5)`, `.waitAnHour()`), never as strings. Duration strings such as `'2d'` or `'30 minutes'` belong in `agent.yaml` only. <!-- @rule RL-c6bf -->
- Modifiers are verbs on the flow line (`.tries(2)`, `.optional()`, `.when(...)`); the object form (`.retry({ tries: 2 })`) is for a full override only. <!-- @rule RL-1104 -->
- A mapping is a function, never a string path. `.with((c) => ...)` is the explicit form; `'input.orderId'` as a mapping is wrong. <!-- @rule RL-1e8e -->
