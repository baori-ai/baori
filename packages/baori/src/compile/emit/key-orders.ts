const head = ['id', 'kind', 'title'] as const
const guards = ['optional', 'condition', 'after'] as const

/** The key order of each kind, as packages/contract/examples/refund/plan.json writes it. */
export const keyOrders: Readonly<Record<string, readonly string[]>> = {
  root: [
    ...['plan', 'agent', 'namespace', 'module', 'version', 'title', 'risk', 'manifest'],
    'captureContent',
    ...['connections', 'memory', 'knowledge', 'input', 'output', 'outputReads', 'budget'],
    ...[
      'parkThreshold',
      'profile',
      'runFolderDays',
      'modelCallback',
      'crypto',
      'steps',
      'onFailed',
    ],
  ],
  tool: [
    ...[
      ...head,
      'tool',
      'service',
      'connection',
      'access',
      'risk',
      'hosts',
      'secrets',
      ...guards,
      'reads',
    ],
    ...['retry', 'input', 'output', 'orUse', 'unique', 'idempotency', 'reconcile', 'approval'],
    ...['slow', 'deadline', 'checkBack', 'otherwise'],
  ],
  ai: [
    ...[...head, 'step', 'model', 'prompt', 'skill', 'mode', ...guards, 'reads', 'input', 'output'],
    ...['orUse', 'unwrap', 'otherwise'],
  ],
  code: [...head, 'step', ...guards, 'reads', 'output', 'orUse', 'unwrap', 'otherwise'],
  gate: [...head, 'condition', 'otherwise'],
  approval: [
    ...[...head, 'approval', 'condition', 'after', 'approvers', 'count', 'via', 'shows'],
    ...[
      'canChange',
      'changeKinds',
      'remindAfter',
      'remindAgainAfter',
      'escalateAfter',
      'escalateTo',
      'within',
    ],
    'otherwise',
    'binds',
  ],
  notify: [...head, 'notification', 'condition', 'after', 'via', 'text', 'dataClasses', 'reads'],
  wait: [...head, 'for', 'until'],
  agent: [...head, 'agent', ...guards, 'reads', 'plan', 'otherwise'],
  parallel: [...head, 'steps'],
  memory: [
    ...[...head, 'memory', 'verb', 'subjectKind', ...guards, 'aboutReads', 'reads', 'fields'],
    ...['increment', 'append', 'shape', 'keepDays', 'maxKb', 'purpose', 'otherwise'],
  ],
  knowledge: [
    ...[...head, 'set', 'verb', 'subjectKind', ...guards, 'forReads', 'aboutReads', 'reads'],
    ...['dataClass', 'sources', 'maxKb', 'embedding', 'modelShaping', 'shapingModels'],
    ...['personalEmbedding', 'search', 'purpose', 'otherwise'],
  ],
  condition: ['reads', 'label', 'check'],
  otherwise: ['action', 'to', 'via', 'reason'],
  retry: ['tries', 'backoff', 'timeout'],
  idempotency: ['supported', 'retention', 'scope'],
}
