import { runEntriesChild, type EntriesRequest } from './child-main.js'

const request = JSON.parse(String(process.argv[2])) as EntriesRequest
process.stdout.write(await runEntriesChild(request))
