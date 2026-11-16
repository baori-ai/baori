# @acme/baori-connector-notes

The notes connector for Baori. It is data: the baori block of package.json declares the hosts, the env key names, the scopes and each tool; openapi.json describes the operations; fake.js answers every tool on fakes. It holds no call code and never reads a key.

## Tools

| Tool       | Access | What it does              |
| ---------- | ------ | ------------------------- |
| `get-note` | read   | Reads one note by its id. |
| `add-note` | write  | Adds a note.              |

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Listing

This package lives in its own repository. Its CI runs the suite on every push. To be listed, pack it, open a pull request on the Baori repository that runs `npm run listing:add -- @acme/baori-connector-notes@0.1.0`, and the listing check reruns the suite there.
