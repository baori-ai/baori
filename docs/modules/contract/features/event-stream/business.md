# The event stream

While an agent runs, it tells the world what is happening, one event per step: a run started, a step started and finished, a tool was called, an approval was requested and answered, money was spent, a write was sent, the guard blocked something.

The events use the AG-UI format unchanged, so existing agent chat screens connect without changes. Baori's own moments (approvals, gates, budgets, data flows, writes) are AG-UI custom events with dotted names such as `approval.requested`.

Every event carries the run id, its position in the run and a trace id, and every step event carries the step's title. So a log line reads like the flow does, and the same stream drives the living view, the run page and the customer's own monitoring tools.
