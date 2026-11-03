import { runChild, type ChildRequest } from './child-main.js'

const request = JSON.parse(String(process.argv[2])) as ChildRequest
process.stdout.write(await runChild(request))
