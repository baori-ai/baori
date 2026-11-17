# Twilio: the API

Driver `twilio` from `@baori/connector-twilio`, on the REST API 2010-04-01 at `https://api.twilio.com/2010-04-01`. Settings: `key` through `env('TWILIO_API_KEY_SID')` and `secret` through `env('TWILIO_API_KEY_SECRET')`, sent as `Authorization: Basic <key:secret>`, and `account`, the Account SID in plain words. Bodies are form-encoded.

| Tool            | Access | Scope   | Call                                             | Input                                                                    |
| --------------- | ------ | ------- | ------------------------------------------------ | ------------------------------------------------------------------------ |
| `send-sms`      | write  | `write` | `POST /Accounts/{AccountSid}/Messages.json`      | `To` and `From` (E.164), `Body` (1 to 1600 characters)                   |
| `get-message`   | read   | `read`  | `GET /Accounts/{AccountSid}/Messages/{Sid}.json` | `Sid` (`SM` or `MM` and 32 hex digits)                                   |
| `list-messages` | read   | `read`  | `GET /Accounts/{AccountSid}/Messages.json`       | `To` and `From` (E.164), `DateSent` (`YYYY-MM-DD`), `PageSize` (1 to 50) |

`AccountSid` is fixed by the build to the connection's `account` and cannot be set by a caller. Each answer is the Message resource: `sid`, `account_sid`, `to`, `from`, `body`, `status`, `direction`, `error_code`, `error_message`, `num_segments`, `price` and dates. A list answers `{messages: [...], page, page_size, next_page_uri, ...}`. `send-sms` answers HTTP 201 and sends no idempotency key.

A webhook entry `entry.webhook('<source>', Agent).signedWith('twilio').on('message.received')` takes Twilio's signed messaging webhooks under the `twilio` scheme: the form fields become the run's event, the id is the `I-Twilio-Idempotency-Token` header, and `AccountSid` must equal the connection's `account`. Set `--console` to the address Twilio calls. See [webhooks](../../../../instructions/webhooks/README.md).
