# Where documents come from: the API

| Surface                        | What it takes and gives                                                                                                                                                                       |
| ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `source(connection, location)` | A connection source of a `Knowledge` class: the connection name in `config/connections.ts` and the place it reads, such as a Drive folder name, a Notion database id or a SharePoint drive id |
| A string in `from`             | A folder in the app, read relative to the project                                                                                                                                             |
| Connector `source` block       | `changes` and `read`, each naming the tool the guard calls and the fields of its answer; `changes.full` when each sync lists everything rather than resuming from a marker                    |
| The sync report                | `failed` names a source that could not be reached; `notRead` lists the documents of a type not read                                                                                           |
