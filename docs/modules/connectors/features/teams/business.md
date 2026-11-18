# Microsoft Teams: business

An approval can be answered in a Teams channel as well as in Slack and the console. The card shows the same values, risk, approvers and deadline as in Slack, with Approve, Refuse and Change, and the change form holds only the fields a person may change. The card is posted by the customer's own Azure bot; Baori never sends or sees it.

Only a person mapped in `config/approvers.ts` by their Microsoft directory id, from the connection's own tenant, can answer, and the same rules as everywhere else decide: the right role, not the run's own starter, before the deadline, and one person counts once across Teams, Slack and the console. A refused press is explained to the person who pressed only.

What it does not do: answer a high-risk approval (the card says to answer it in the console after signing in again, and links there), accept an answer from another organisation's Teams, or reach any address outside Microsoft's declared hosts. It is proven on fakes; the live check waits for a tenant and a bot.
