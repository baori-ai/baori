import type { DraftDescription } from '@baori/contract'

import type { CreatedFile } from './app-files.js'

/**
 * Paqad's committed files, pre-made at the repository root (AF-D28, AF-D130): the project profile and the
 * configs. Stage models are named by role only (AF-D96) and no hud line is written (AF-D123). Written only when
 * the repository has no .paqad/ yet; an existing one is left as it is.
 */
export function paqadFiles(draft: DraftDescription): readonly CreatedFile[] {
  return [
    {
      path: '.paqad/project-profile.yaml',
      text: [
        'project:',
        `  name: ${draft.name}`,
        `  id: ${draft.name}`,
        `  description: ${JSON.stringify(draft.job)}`,
        'commands:',
        '  install: npm --prefix agents install',
        '  dev: npm --prefix agents run dev',
        '  test: npm --prefix agents test',
        '  build: npm --prefix agents run build',
        '',
      ].join('\n'),
    },
    { path: '.paqad/configs/paqad.yaml', text: 'schema_version: 1\n' },
    {
      path: '.paqad/configs/models.yaml',
      text: [
        'schema_version: 1',
        '# Stage models by role (AF-D96): each host maps a role to its own models.',
        'stage_models:',
        '  planning: strong',
        '  specification: strong',
        '  review: strong',
        '  development: fast',
        '  documentation_sync: cheap',
        '',
      ].join('\n'),
    },
  ]
}
