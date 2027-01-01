# Lead follow-up

A small sales team answers each new lead the same day. When a lead comes in, Baori finds the person in HubSpot, drafts a short, friendly reply, and waits for a person twice: once before the mail goes, and once before a note about it is saved on the contact. It plays on fakes with no key and no HubSpot account.

The app lives in `agents/` (AF-D165). Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

Node 25 or later. The guard comes ready with `npm install`; in a clone of the Baori repository dev builds it, which needs Go.

```sh
npm install
npm run build
```

`npm run build` builds the two agents into `.baori/plans/` and `npx baori doctor` lists the `hubspot`, `mail` and `anthropic` connections, each with its dot.

## The story

1. A lead arrives: a form hands in a name, an email and a message, or HubSpot sends a signed event for a new contact.
2. The contact is looked up in HubSpot, by the contact id the event names or by the email. A lead with neither, one HubSpot does not know, or a contact with no email ends here with its reason, and nothing is drafted or sent.
3. A follow-up is drafted: a subject and a few lines that answer the message and offer a short call.
4. A person approves the send. The approval shows the recipient, the subject and the exact text; nothing goes out before it, and a declined send sends nothing and saves nothing.
5. A person approves the note. The approval shows the note body that says what was sent; a declined note leaves the mail sent once and saves no note, and the run says it stopped there.
6. The note is saved on the contact in HubSpot, with exactly the body the person approved, dated when the lead came in, or when the mail was sent if the lead names no time.

The mail send was a stand-in for the email connector; it now goes through `@baori/connector-email`, whose fake records each send in an outbox on fakes and whose live connection sends over SMTP with TLS from the one fixed address the approval shows.

## Run it

From `agents/`, `npm run dev` builds the agent, starts the guard and the worker on fakes, and prints how to start a lead and how to answer each approval. Try this input, a contact the HubSpot fake knows:

```json
{ "name": "Robin", "email": "robin.example@example.com", "message": "Could you send a price list?" }
```

The flow is in `app/sales/agents/follow-up/FollowUp.ts`, its permissions in `app/sales/agents/follow-up/agent.yaml`, and the two approvals in `app/sales/approvals/`. `npm test` runs the example's own tests.

## A loop over a list

`app/sales/agents/lead-list/` is a second, smaller agent: a loop. It goes through a list of leads with `.each`, runs the same step for each one and says who to answer first. Each result is kept under the lead's own id, so a run that is cut off goes on with the leads left. Start it with this input on the agent `lead-list`:

```json
{
  "leads": [
    { "id": "a", "message": "Could you send a price list?" },
    { "id": "b", "message": "Nice to meet you." }
  ]
}
```

## Going live

Set `HUBSPOT_CLIENT_ID` and `HUBSPOT_CLIENT_SECRET` in `.env`, and set `account` in `config/connections.ts` to your HubSpot account id: an event from any other account starts nothing. HubSpot signs each webhook over the address it posted to, so start the guard with `--console` set to the public address HubSpot posts to. Without it the guard checks the signature against its own listening address, and a delivery through a proxy fails verification. The webhook subscribes to `contact.creation` with `.on`, so a signed delivery of several new contacts starts one run per contact, and a resent delivery starts none.

## Docs

- [The HubSpot connector](../../docs/modules/connectors/features/hubspot/business.md)
- [The module summary](../../docs/modules/lead-follow-up/index/summary.md)
- [Decisions made while building it](../../docs/decisions-during-build.md)
