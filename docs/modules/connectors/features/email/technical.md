# Email: technical

Package: [packages/connector-email](../../../../../packages/connector-email/README.md), data only, transport `mail`. Facts with their sources, read on 15 November 2026, are in the package README; the ones the code rests on:

- Implicit TLS is port 465 for submission and 993 for IMAP, and both STARTTLS and implicit TLS are allowed (https://www.rfc-editor.org/rfc/rfc8314.txt, sections 3.2 and 3.3).
- SMTP: EHLO, AUTH PLAIN over TLS only, MAIL, RCPT, DATA ended by `<CRLF>.<CRLF>`; a lost answer after the final dot can duplicate on a retry, and there is no idempotency key (https://www.rfc-editor.org/rfc/rfc5321.txt, https://www.rfc-editor.org/rfc/rfc4954.txt).
- IMAP: EXAMINE opens a mailbox read-only, BODY.PEEK does not set Seen, UID SEARCH and UID FETCH use UIDs, a literal is `{n}` then n octets (https://www.rfc-editor.org/rfc/rfc9051.txt, sections 4.3, 6.3.3, 6.4.5, 6.4.9).
- Go's net/smtp `NewClient` takes an existing connection and `PlainAuth` refuses a connection without TLS; the standard library has no IMAP package (https://pkg.go.dev/net/smtp, https://pkg.go.dev/std).

How the guard holds it:

- **Build.** `package-mail.ts` reads `smtp`, `imap` and `from`, refuses port 25, implicit TLS on 110, 143 or 587, a `tls` other than `implicit` or `starttls`, a missing server and a sender that is not one address, each with `connection-bad-setting`; the connection's hosts are the two server hosts and its compiled `mail` block holds the endpoints. `send-mail`'s `from` input is fixed to the setting by `const` and `default`, so the approval shows it and no caller sets another.
- **Fence.** `connections/tlsdial.go`: `DialTCP` allows only the declared hosts and the two declared ports, resolves once, refuses private, loopback and rebinding answers and dials the checked address; `Secure` completes the TLS handshake (TLS 1.2 minimum, the fence's roots, the declared host) before it returns.
- **Executor.** `connector/mail`: SMTP through `net/smtp` on the fenced connection, STARTTLS refused when not offered or failing; a minimal IMAP client (LOGIN, EXAMINE, UID SEARCH from plain fields, UID FETCH BODY.PEEK[], LOGOUT) with every literal and the whole answer capped by `live.maxAnswer`; text read through `mailtext`. `connector.Live` sends a mail connection's tools to it, and `Callable` lists them live with their hosts.

Proofs: `runtime/internal/connections/tlsdial_test.go`, `runtime/internal/connector/mail/*_test.go`, `runtime/internal/connector/vendortest/mail_test.go`, `runtime/internal/engine/email_write_test.go`, `packages/baori/test/connector-mail-build.test.ts`, `packages/contract/test/connector-transport.test.ts`, the package tests, `test/lead-follow-up-play.test.ts`, `test/connector-batch-secrets.test.ts` and `test/connector-email-smoke.test.ts`.
