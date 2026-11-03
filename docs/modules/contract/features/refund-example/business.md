# The hand-written refund example

The refund agent from Acme Shop, written out by hand in all three documents: its `agent.yaml`, its compiled plan and the event log of one run. It is the reference the whole first slice is built against.

The agent: classify the ticket; stop unless it is a refund, otherwise hand it to support; look up the order and, if possible, the customer; check for fraud; over 100 EUR the support lead approves, over 1,000 EUR two people approve; wait ten minutes; issue the refund, two tries, or fall back to a manual refund; draft the reply, or use the template; tell the team.

The plan is the target: when the framework is built, compiling the refund classes must produce this plan exactly. The event log is one run on fakes, which shows what the living view will play.
