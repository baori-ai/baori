import { runConfigChild, type ConfigRequest } from './child-main.js'

const request = JSON.parse(String(process.argv[2])) as ConfigRequest
process.stdout.write(await runConfigChild(request))
