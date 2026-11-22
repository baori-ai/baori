import { parse } from 'yaml'

/** The workspaces, Baori folders and Go packages phase H adds, which every gate must list. */
export const PHASE_H_WORKSPACES = ['packages/momo', 'packages/brain', 'examples/pilot-brain']

export const PHASE_H_BAORI_FOLDERS = [
  'packages/baori/src/usage',
  'packages/baori/src/learning',
  'packages/baori/src/brain',
]

export const PHASE_H_GO_PACKAGES = [
  'runtime/internal/hooks',
  'runtime/internal/hooks/hookstest',
  'runtime/internal/hooks/hookscheck',
  'runtime/internal/learning/learningtest',
  'runtime/internal/learning/signals',
  'runtime/internal/learning/signals/signalstest',
  'runtime/internal/learning/cases',
  'runtime/internal/learning/lessons',
  'runtime/internal/learning/fleet',
  'runtime/internal/learning/tools',
  'runtime/internal/learning/apply',
  'runtime/internal/learning/apply/applytest',
  'runtime/internal/learning/rewrite',
  'runtime/internal/learning/replay',
  'runtime/internal/learning/inbox',
  'runtime/internal/learning/brief',
  'runtime/internal/learning/tickets',
  'runtime/internal/learning/health',
  'runtime/internal/learning/licence',
  'runtime/internal/learning/switch',
  'runtime/internal/brain',
  'runtime/internal/brain/braintest',
  'runtime/internal/brain/picture',
  'runtime/internal/brain/rules',
  'runtime/internal/brain/tools',
  'runtime/internal/brain/inputs',
  'runtime/internal/brain/board',
  'runtime/internal/builtin',
  'runtime/internal/approvers',
  'runtime/internal/knowledge/home',
  'runtime/internal/store/sqlstore/runtenant',
  'runtime/internal/store/sqlstore/versiontable',
  'runtime/internal/store/sqlstore/learntable',
  'runtime/internal/store/sqlstore/picturetable',
  'runtime/cmd/guard/phasehwire',
]

interface MapNode {
  readonly source_paths?: readonly string[]
  readonly features?: readonly MapNode[]
}

export const mappedPaths = (read: (path: string) => string): string[] => {
  const map = parse(read('docs/instructions/rules/module-map.yml')) as { modules: MapNode[] }
  return map.modules.flatMap((module) => [
    ...(module.source_paths ?? []),
    ...(module.features ?? []).flatMap((feature) => feature.source_paths ?? []),
  ])
}

export const rootOf = (path: string): string => path.split('/')[0] ?? ''
