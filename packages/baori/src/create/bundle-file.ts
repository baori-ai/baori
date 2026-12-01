import type { CreatedFile } from './app-files.js'
import { BUNDLED_PAQAD_VERSION } from './paqad-version.js'

/** Where Paqad reads which plugin brings it, under what name and at which version. */
const BUNDLE_PATH = '.paqad/configs/bundle.yaml'

/**
 * The committed bundle file that tells Paqad it runs inside the Baori plugin: the display name, the plugin
 * identity, the marketplace it comes from, the agent prefix and the Paqad version the plugin bundles. Block
 * style, so the session sync can change the managed_version line alone.
 */
export function bundleFile(version: string = BUNDLED_PAQAD_VERSION): CreatedFile {
  return {
    path: BUNDLE_PATH,
    text: [
      'schema_version: 1',
      'display_name: Baori',
      'plugin_id: baori@eliyce',
      'marketplace:',
      '  key: eliyce',
      '  source:',
      '    source: github',
      '    repo: Eliyce/plugins',
      'agent_prefix: baori-',
      `managed_version: ${version}`,
      '',
    ].join('\n'),
  }
}
