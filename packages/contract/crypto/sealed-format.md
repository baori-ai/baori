# Sealed value format

Baori seals some stored values, such as memory fields, mail confirmation links and held test values, so that only a
server holding the right key can read them. This page describes the bytes of one sealed value. It is enough to read a
sealed value in any language: you need the key the value names, the caller's context, and an AES-256-GCM
implementation from your language's standard library.

Format version 1 is described here. Every sealed value Baori writes carries this header, so a reader always knows which
cipher and which key sealed it (decision D172).

## Layout

Byte offsets start at 0. L is the length of the key id.

| Bytes            | Size     | Meaning                                                                         |
| ---------------- | -------- | ------------------------------------------------------------------------------- |
| 0 to 1           | 2        | Magic: `0xB5 0x53`. Marks a tagged sealed value.                                |
| 2                | 1        | Format version: `0x01`.                                                         |
| 3                | 1        | Cipher id, from the table below.                                                |
| 4                | 1        | L, the key id length, from 1 to 32.                                             |
| 5 to 4+L         | L        | The key id, ASCII, using only `A-Z a-z 0-9 : . _ -`.                            |
| 5+L to 5+L+N-1   | N        | The nonce. N is set by the cipher: 12 bytes for cipher `0x01`.                  |
| 5+L+N to the end | the rest | The ciphertext, followed by the cipher's authentication tag (16 bytes for GCM). |

The header is bytes 0 to 4+L: the magic, the format version, the cipher id, the key id length and the key id.

## Cipher ids

A cipher id is never reused for a different cipher, even after the cipher is retired.

| Id     | Cipher      | Notes                                                |
| ------ | ----------- | ---------------------------------------------------- |
| `0x00` | reserved    | Never written.                                       |
| `0x01` | aes-256-gcm | 32-byte key, 12-byte nonce, 16-byte tag.             |
| `0xFE` | swap-drill  | Test only. A release build never writes or reads it. |
| `0xFF` | reserved    | Never written.                                       |

A reader refuses a cipher id it does not know. It never guesses.

## Additional data

The cipher authenticates additional data that is not stored in the value. For format version 1 the additional data is:

1. the header bytes (bytes 0 to 4+L), followed directly by
2. the caller's context: the bytes that bind the value to where it belongs. For a memory field this is the tenant, the
   memory, the subject digest and the field name, exactly as the sealing site builds it today.

So a value whose header was changed, or a value copied to another tenant, memory, subject or field, fails to open.

## Opening a value, step by step

1. Check that the value is at least 5 bytes long and starts with `0xB5 0x53 0x01`.
2. Read the cipher id at byte 3. If it is not a cipher you know, refuse the value.
3. Read L at byte 4. If L is 0 or more than 32, refuse the value. Read the key id from the next L bytes.
4. Find the key with that id in the key store. If there is none, refuse the value.
5. Read the nonce (12 bytes for `0x01`). The rest of the value is the ciphertext with its tag.
6. Build the additional data: bytes 0 to 4+L of the value, then the caller's context.
7. Open the ciphertext with the key, the nonce and the additional data. If authentication fails, refuse the value.

Refusals name the job and the key id only. They never include the value, the key or the plaintext.

## Values written before this format

Values sealed before this format have no header: they are the 12-byte nonce followed by the AES-256-GCM ciphertext and
tag, with the caller's context alone as additional data. The crypto suite lists them in `stillAccepted` as
`sealing` / `aes-256-gcm-untagged` with an end date of 2027-06-30.

A value that does not start with `0xB5 0x53 0x01`, or that does but fails to open, is tried in this older form, only
while that `stillAccepted` entry is in date, against the older keys in order. A value opened this way is sealed again
in format version 1 on its next write. After the end date the older form is refused, and a CI check fails before that
day comes.

A release that writes this format cannot be rolled back to a release that only reads the older form.

## Example

A value sealed with cipher `0x01` under the key id `s1:env-live` (11 bytes) starts:

```
B5 53 01 01 0B 73 31 3A 65 6E 76 2D 6C 69 76 65  <12-byte nonce>  <ciphertext and 16-byte tag>
```

Its additional data is those first 16 bytes followed by the caller's context.
