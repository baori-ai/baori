# HubSpot CRM: the API

| Tool              | Access | Scope                        | Input                                                                                  | Output                                   |
| ----------------- | ------ | ---------------------------- | -------------------------------------------------------------------------------------- | ---------------------------------------- |
| `get-contact`     | read   | `crm.objects.contacts.read`  | `contactId`, optional `idProperty: 'email'`                                            | The contact with its properties          |
| `search-contacts` | read   | `crm.objects.contacts.read`  | The email (EQ), `limit` (10 by default, at most 200), `after`                          | Matching contacts and the next cursor    |
| `create-contact`  | write  | `crm.objects.contacts.write` | `properties`                                                                           | The new contact                          |
| `update-contact`  | write  | `crm.objects.contacts.write` | `contactId`, `properties`                                                              | The changed contact                      |
| `get-deal`        | read   | `crm.objects.deals.read`     | `dealId`                                                                               | The deal with its properties             |
| `search-deals`    | read   | `crm.objects.deals.read`     | The words of the deal name (CONTAINS_TOKEN), `limit`, `after`                          | Matching deals and the next cursor       |
| `update-deal`     | write  | `crm.objects.deals.write`    | `dealId`, `properties`; `pipeline` and `dealstage` as internal ids                     | The changed deal                         |
| `create-note`     | write  | `crm.objects.contacts.write` | `properties.hs_note_body`, `properties.hs_timestamp`, `associations` (contact or deal) | The saved note                           |
| `search-notes`    | read   | `crm.objects.contacts.read`  | The contact id, `limit`, `after`                                                       | The notes on that contact and the cursor |

| Setting in `config/connections.ts` | What it takes                                                                               |
| ---------------------------------- | ------------------------------------------------------------------------------------------- |
| `driver`                           | `hubspot`                                                                                   |
| `clientId`, `clientSecret`         | `env('HUBSPOT_CLIENT_ID')`, `env('HUBSPOT_CLIENT_SECRET')`: the app's OAuth client          |
| `account`                          | The HubSpot account id (portal id); a webhook event naming any other account starts nothing |

A webhook entry `entry.webhook('<source>', Agent).signedWith('hubspot')` checks the `hubspot-v3` signature with `HUBSPOT_CLIENT_SECRET`; see [webhooks](../../../../instructions/webhooks/README.md).
