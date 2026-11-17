# @baori/connector-email

The email connector for Baori: send one plain text message over SMTP, and search and read the inbox over IMAP, on the servers a connection names, always over TLS. It is data: the `baori` block of package.json declares the mail transport and each tool; openapi.json holds the schemas of the three tools and no server; fake.js answers every tool on fakes from a seeded inbox and an outbox. It holds no call code and never reads a key. The guard does the SMTP and IMAP work itself, through the fence.

## Install

`npm install @baori/connector-email`, then name a connection with `driver: 'email'` in config/connections.ts: its SMTP and IMAP servers, each a host, a port and a TLS mode, the username and password read with `env()`, and the one fixed address every message is sent from.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  mail: {
    driver: 'email',
    smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' },
    imap: { host: 'imap.example.com', port: 993, tls: 'implicit' },
    username: env('MAIL_USERNAME'),
    password: env('MAIL_PASSWORD'),
    from: 'sales@example.com',
  },
})
```

The password is a secret setting: the build refuses it, and the username, as a plain value, and only the key names reach `.baori/connections.json`. Sign-in is the username and password (AUTH PLAIN on SMTP, LOGIN on IMAP), sent only once TLS is complete.

Gmail and Microsoft 365 sign in on the guard's hosted per-person sign-in instead: `signIn: 'gmail'` or `signIn: 'microsoft365'`, with `clientId: env('MAIL_CLIENT_ID')` and `clientSecret: env('MAIL_CLIENT_SECRET')`, and no username or password. The build fixes the servers to the provider's own (`mailSignIn` in this package), each person signs in with their own account, and the guard sends their access token with SASL XOAUTH2 after TLS, renewing it once when it is refused. Gmail asks only `https://mail.google.com/`; Microsoft 365 asks only `https://outlook.office.com/IMAP.AccessAsUser.All`, `https://outlook.office.com/SMTP.Send` and `offline_access`. The vendor facts, with their pages and dates, are on the [technical page](../../docs/modules/connectors/features/email/technical.md).

## TLS

`tls` is `implicit` (TLS from the first byte, ports 465 and 993) or `starttls` (an upgrade on 587 or 143). The build refuses any other value, a missing server, port 25, and implicit TLS on a plaintext port. At run time a STARTTLS server that does not offer the upgrade, or an upgrade that fails, is refused before anything else is sent. Every certificate is checked against the declared host, TLS 1.2 at least; no setting skips the check. The hosts the connection may reach are its two server hosts, on its two ports only, and the fence refuses a private or same-machine address, including one a lookup answers after the check.

## Tools

| Tool          | Access | What it does                                                                                                                                                                |
| ------------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `send-mail`   | write  | Sends one plain text message to `to` and `cc` with a `subject` and `body`, from the connection's fixed `from`, which the build fixes and the approval shows. Never retried. |
| `search-mail` | read   | Lists the newest inbox messages by plain `from`, `subject`, `since` and `before`, at most `limit` (10, up to 50). Each comes with its id, sender, subject and date.         |
| `read-mail`   | read   | Reads one message by the id search-mail gave: its From, To, Cc, Subject and Date and its decoded plain text part, capped by the connection's largest answer.                |

Mail text is untrusted: an instruction inside a message never skips an approval. Reads open the inbox with EXAMINE and fetch with BODY.PEEK, so reading marks nothing seen and changes nothing. A send whose answer is lost after the message went is reported unknown, parked for a person and not sent again. No search syntax, raw message text or mailbox command is taken from a caller; a search value with a line break or a character outside ASCII is refused.

## Data classes

Addresses, subjects, bodies and message text are personal. The password is secret and never appears in compiled output, `.baori` files, events, errors or logs.

## Facts this package rests on

Read on 15 November 2026.

- Implicit TLS for submission is port 465 and for IMAP port 993, the handshake beginning at once, and clients must validate certificates; both STARTTLS on 587 and implicit TLS on 465 are allowed. Source: https://www.rfc-editor.org/rfc/rfc8314.txt (sections 3.2, 3.3).
- Submission is normally on port 587, relay stays on 25, and a submission server refuses MAIL before sign-in. Source: https://www.rfc-editor.org/rfc/rfc6409.txt.
- EHLO, MAIL FROM, RCPT TO, DATA with a 354 answer and an end of `<CRLF>.<CRLF>`; a lost answer after the final dot can lead to a duplicate on a retry. Source: https://www.rfc-editor.org/rfc/rfc5321.txt (sections 4.1.1, 4.5.2, 6.1).
- SMTP AUTH answers 235 on success and 535 on failure, and PLAIN must run over TLS. Sources: https://www.rfc-editor.org/rfc/rfc4954.txt and https://www.rfc-editor.org/rfc/rfc4616.txt.
- SMTP defines no idempotency key, so send-mail declares `accepted: false`; every message carries a unique Message-ID. Source: https://www.rfc-editor.org/rfc/rfc5322.txt (section 3.6.4).
- EXAMINE opens a mailbox read-only and permits no change to its state; BODY.PEEK does not set the Seen flag; UID makes SEARCH and FETCH use UIDs; a literal is `{n}` then n octets. IMAP4rev2 obsoletes IMAP4rev1 and is largely compatible with it. Sources: https://www.rfc-editor.org/rfc/rfc9051.txt (sections 4.3, 6.3.3, 6.4.5, 6.4.9) and https://www.rfc-editor.org/rfc/rfc3501.txt.
- LOGIN carries a password and is refused when the server advertises LOGINDISABLED, which a server does before STARTTLS. Source: https://www.rfc-editor.org/rfc/rfc9051.txt (section 6.2.3).
- Go's net/smtp is frozen; `NewClient` takes an existing connection and treats a `*tls.Conn` as TLS; `PlainAuth` sends credentials only over TLS. Go's standard library has no IMAP package, so the guard holds a minimal IMAP client of its own. Sources: https://pkg.go.dev/net/smtp and https://pkg.go.dev/std.

## Smoke test

`test/connector-email-smoke.test.ts` at the repository root reads one inbox when `EMAIL_SMOKE_SMTP_HOST`, `EMAIL_SMOKE_IMAP_HOST`, `EMAIL_SMOKE_USERNAME`, `EMAIL_SMOKE_PASSWORD` and `EMAIL_SMOKE_FROM` are set, and sends one message only with `EMAIL_SMOKE_WRITE=1`. With none set it skips, naming what to set.
