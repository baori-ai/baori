# @baori/connector-google-drive

The Google Drive connector for Baori. It feeds a knowledge set from the Drive files a person picks. It is data and holds no call code: the `baori` block of its `package.json` declares the hosts, the sign-in and the source; `openapi.json` describes the five operations; `fake.js` answers each on fakes. It never reads a key.

- The hosts the guard may reach: `oauth2.googleapis.com`, to renew the access token, and `www.googleapis.com`, to list and read files.
- Sign-in: the person signs in once with their own Google account on the guard's sign-in page, opened by `baori connect drive`, asking for `https://www.googleapis.com/auth/drive.file` and no other scope. Google gives a refresh token on that first consent; the guard alone keeps it, sealed in its store, and renews a short-lived access token from it a minute before expiry. No token reaches the worker, an event, a log or a report.
- The env keys it names: `GOOGLE_DRIVE_CLIENT_ID` and `GOOGLE_DRIVE_CLIENT_SECRET`, the OAuth client only. The package holds the names and never a value.

## Why drive.file and the Picker

`drive.file` is not a sensitive scope: it reaches only the files the person picks with the Google Picker, or opens with the app. `drive.readonly` would reach every file and needs Google's verification and a security assessment. So the person picks the policy files to share; a file added to a folder later is not seen until it is picked too. The ruling is D-01M7AF174WEBT420S7DEZNQR6N.

The guard hosts the sign-in and the Picker. After the sign-in, its page offers "Choose the files Baori may read", which opens the Google Picker on a guard page that holds only the short-lived access token, for the person who has signed in, once. The files picked there are the ones the connection reads. `signInAddress({ clientId, redirectUri, state })` still gives Google's OAuth web-server address for a project that wants to show it itself.

## Tools

| Tool                         | Access | What it does                                                                                     |
| ---------------------------- | ------ | ------------------------------------------------------------------------------------------------ |
| `google-drive/list-files`    | read   | Lists the files the app may read, with their type and trash flag, or those a search query finds. |
| `google-drive/download-file` | read   | Downloads one file as it is (`alt=media`).                                                       |
| `google-drive/export-file`   | read   | Exports one Google Doc, Sheet or Slides file as text.                                            |

| `google-drive/create-file` | write | Creates one text file in a folder, for a knowledge set's document home. |
| `google-drive/update-file` | write | Replaces one file's text and answers its new version. |

`google-drive/list-files`, `google-drive/download-file` and `google-drive/export-file` are source-only tools: they feed a knowledge set, and the guard calls them live only for that set's sync and, for list-files, its document home. An agent step granted one is not live-callable: `baori doctor` shows it as not live-callable, and a live run refuses the step before any key is read (`TestAgentGrantOfASourceOnlyToolIsNotLiveCallable` in `runtime/internal/connector/live_test.go`). The two write tools are the document home of a knowledge set, below.

## Document home

The package declares `documentHome`: `create-file` stores a new document, `list-files` lists the files and `update-file` replaces one, with the file `version` as the precondition. A knowledge set names a connection of this package in `config/knowledge.ts` to keep its learned entries as files. The guard reads the file's version from `list-files` right before it updates, under its own write lock for the set, and refuses the update when the version is not the one the caller read. Unconfirmed: the create call sends the name and folder as query values with a text body where Drive's own call uses a multipart body, and an update by another writer in the instant between the check and the update is not caught. Both are proven on fakes only; confirm them against a real Drive folder before a project homes a set here.

## How a sync reads Drive

Each sync lists the picked files whole (`full: true`); the changes feed is not used. A file in the trash, or no longer listed, is withdrawn from the set. A Google Doc is exported as Markdown, Slides as plain text and a Sheet as CSV, its first sheet only. A `text/plain`, `text/markdown` or `text/csv` file is downloaded as it is. A PDF, a Word file and every other type are counted as not read in the sync report, never guessed.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, each value read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  drive: {
    driver: 'google-drive',
    clientId: env('GOOGLE_DRIVE_CLIENT_ID'),
    clientSecret: env('GOOGLE_DRIVE_CLIENT_SECRET'),
  },
})
```

Name it as a source of a knowledge set:

```ts
import { Knowledge, source } from 'baori'

export class Policies extends Knowledge {
  override readonly key = 'policies'
  override readonly purpose = 'Answers from what the shop wrote down.'
  override readonly from = ['knowledge/policies', source('drive', 'Policies')]
}
```

Run `baori connect drive` once to sign in and pick the files, then sync it with `baori knowledge:sync Policies`. On fakes the files come from `fake.js`, with no sign-in and no network.

## Check it

```sh
npm test --workspace packages/connector-google-drive
```

It runs the Baori connector suite, its source assertions included, on this folder, then checks the scope asked for, the source and the fake.

## Docs

See [Knowledge sync](../../docs/modules/knowledge/features/sync/api.md), [Connectors](../../docs/instructions/connectors/README.md), and Google's [web-server flow](https://developers.google.com/identity/protocols/oauth2/web-server), [Drive scopes](https://developers.google.com/workspace/drive/api/guides/api-specific-auth), [Google Picker](https://developers.google.com/workspace/drive/picker/guides/overview) and [export formats](https://developers.google.com/workspace/drive/api/guides/ref-export-formats).
