import { connectorFindings } from '../suite.js'

const { folder } = JSON.parse(String(process.argv[2])) as { folder: string }
process.stdout.write(JSON.stringify(await connectorFindings(folder)))
