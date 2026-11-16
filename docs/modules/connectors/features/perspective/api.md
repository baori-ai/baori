# Perspective: the API

Driver `perspective` from `@baori/connector-perspective`, on Perspective's API at `https://api.perspective.co`. Settings: `key` through `env('PERSPECTIVE_TOKEN')`, sent in the `x-perspective-api-key` header. No webhook secret: Perspective signs nothing.

| Tool          | Access | Scope      | Input                   |
| ------------- | ------ | ---------- | ----------------------- |
| `get-contact` | read   | `crm:read` | `funnelId`, `contactId` |

A webhook entry `entry.webhook('<source>', Agent).signedWith('perspective')` takes Perspective's New Lead notices under the `hint` scheme: no signature is checked, the sender's rate limit still applies, and the run's input is exactly `{ "contactId": "<id>" }`. The agent reads the contact with `get-contact`. See [webhooks](../../../../instructions/webhooks/README.md).
