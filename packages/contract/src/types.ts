/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */

/**
 * What the output mapping reads from the context.
 */
export type Reads = string[]
/**
 * A duration such as 5s, 10m, 2d, 1w.
 */
export type Duration = string
export type Risk = 'low' | 'medium' | 'high'
/**
 * A connection and the access granted on it, as name:read or name:write. Read and write are separate grants: write does not cover read.
 */
export type ConnectionGrant = string
/**
 * The connections the agent may use and at which access, copied from agent.yaml by the compiler. An inlined sub-agent plan carries its own agent's grants. The guard refuses a tool step whose connection is not granted here at the step's access.
 */
export type ConnectionGrants = ConnectionGrant[]
/**
 * A memory and the access granted on it, as name:read or name:write. Read and write are separate grants, and a write grant reads nothing, since remember returns nothing.
 */
export type MemoryGrant = string
/**
 * The memories the agent may recall or write, copied from agent.yaml by the compiler. The guard refuses a memory step whose memory is not granted here at the step's verb: recall and forget need read or write as the verb needs, remember needs write.
 */
export type MemoryGrants = MemoryGrant[]
/**
 * A knowledge set granted for search, as name:read. No agent writes knowledge, so there is no write grant.
 */
export type KnowledgeGrant = string
/**
 * The knowledge sets the agent may search, copied from agent.yaml by the compiler. The guard refuses a knowledge step whose set is not granted here.
 */
export type KnowledgeGrants = KnowledgeGrant[]
/**
 * The steps, in order. The top level is a sequence.
 *
 * @minItems 1
 */
export type Steps = [Step, ...Step[]]
export type Step =
  | ToolStep
  | AiStep
  | CodeStep
  | GateStep
  | ApprovalStep
  | NotifyStep
  | WaitStep
  | WaitForStep
  | AgentStep
  | MemoryStep
  | KnowledgeStep
  | ParallelStep
  | SequenceStep
  | EachStep
  | ReduceStep
  | ResearchStep
/**
 * A lookup or an action against a system. A write is dispatched write-ahead under a runtime-minted operation id; its outcome is pending, sent, done, failed or unknown; an unknown write is never retried, replaced or passed until reconciled.
 */
export type ToolStep = Common & {
  kind: 'tool'
  /**
   * The tool's name as declared in agent.yaml.
   */
  tool: string
  /**
   * The system the tool talks to (shop, payments); gives the living view its logo.
   */
  service?: string
  access: 'read' | 'write'
  /**
   * The connection the tool declares; its access is the step's access.
   */
  connection?: string
  /**
   * Hosts the guard lets this tool reach.
   */
  hosts?: string[]
  /**
   * Secret names the guard may swap in for this tool, on its declared hosts only.
   */
  secrets?: string[]
  input?: Schema2
  output?: Schema2
  connect?: Retry1
  unique?: Reads2
  /**
   * The provider's idempotency contract, declared by the connector, never by the developer.
   */
  idempotency?: {
    supported?: boolean
    retention?: Duration
    scope?: 'account' | 'key' | 'global'
  }
  /**
   * The tool class defines reconcile(op): it can ask the provider what happened to an operation whose outcome is unknown.
   */
  reconcile?: boolean
  /**
   * The tool starts an outside job and returns nothing: the run parks and its answer arrives at a signed ticket address on the front door. Only true is written; a quick tool leaves it out.
   */
  slow?: true
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  deadline?: string
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  checkBack?: string
  /**
   * The step's key: how its output is reached in later steps, c.<key>.
   */
  approval?: string
}
/**
 * The step's key: how its output is reached in later steps, c.<key>.
 */
export type StepId = string
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads1 = string[]
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads2 = string[]
export type AiStep = Common & {
  kind: 'ai'
  /**
   * The AI step's name as declared in agent.yaml.
   */
  step: string
  /**
   * A tier (cheap, strong) or a pinned model (anthropic:claude-haiku-4-5).
   */
  model: string
  /**
   * Path of the prompt file, or inline text.
   */
  prompt?: string
  /**
   * Name and version of a released skill, for example writing-refund-replies@1.2.0.
   */
  skill?: string
  /**
   * How the step waits for its answer: live on the open call, by callback, or as a batch job. With none the guard picks live or callback; batch is refused at build until batch jobs are built.
   */
  mode?: 'live' | 'callback' | 'batch'
  input?: Schema2
  output: Schema3
  /**
   * When the output has one field, its name: the context holds the value, not the object.
   */
  unwrap?: string
}
export type CodeStep = Common & {
  kind: 'code'
  /**
   * The code step's class name in kebab-case.
   */
  step?: string
  input?: Schema2
  output?: Schema2
  /**
   * When the output has one field, its name: the context holds the value, not the object.
   */
  unwrap?: string
}
/**
 * Continue only when the condition holds; otherwise the run stops with the named action (.stopUnless).
 */
export type GateStep = Common & {
  kind: 'gate'
}
/**
 * Waits for a person. With a condition, the wait only happens if it holds; a skipped approval still returns the shown values.
 */
export type ApprovalStep = Common & {
  kind: 'approval'
  /**
   * The approval's name in agent.yaml (the class in kebab-case, or the role).
   */
  approval?: string
  /**
   * Roles or people, for example support-lead.
   *
   * @minItems 1
   */
  approvers: [string, ...string[]]
  /**
   * How many approvals are needed (two for four eyes).
   */
  count?: number
  via: Via1
  shows?: Reads3
  /**
   * Shown fields the approver may change, for example amount. A name may be a dotted path such as meeting.start, matched whole segment by whole segment; a top-level key with that exact dotted name wins.
   */
  canChange?: string[]
  /**
   * How a changed value is checked, by canChange name. text admits any changed string; start and end admit only an ISO 8601 date-time, and an end must be after the start.
   */
  changeKinds?: {
    [k: string]: 'text' | 'start' | 'end'
  }
  remindAfter?: Duration
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  remindAgainAfter?: string
  escalateAfter?: Duration
  escalateTo?: string[]
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  within?: string
  /**
   * The step's key: how its output is reached in later steps, c.<key>.
   */
  binds?: string
}
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads3 = string[]
export type NotifyStep = Common & {
  kind: 'notify'
  /**
   * A named notification from agent.yaml, when a class is used.
   */
  notification?: string
  via: Via2
  /**
   * The message when given inline in the flow.
   */
  text?: string
  /**
   * The classes this message may carry.
   */
  dataClasses?: DataClass[]
}
export type DataClass = 'public' | 'internal' | 'personal' | 'secret'
/**
 * A pause as its own visible step (.waitMinutes, .waitUntil). Exactly one of for or until, checked by the compiler.
 */
export type WaitStep = Common & {
  kind: 'wait'
  for?: Duration
  until?: string
}
/**
 * Blocks until an outside event arrives that matches (.waitFor).
 */
export type WaitForStep = Common & {
  kind: 'waitFor'
  /**
   * The event class in kebab-case, for example customer-replied.
   */
  event: string
  /**
   * Where the event comes from: zendesk, stripe, http.
   */
  source?: string
  payload?: Schema2
  within: Duration
}
/**
 * A whole agent as one step. Its permissions can only shrink.
 */
export type AgentStep = Common & {
  kind: 'agent'
  agent: ShortName
  /**
   * The sub-agent's compiled plan, inline because it is built and released with this agent.
   */
  plan: {
    /**
     * Plan format version.
     */
    plan: 1
    /**
     * The agent's short name, as written in agent.yaml.
     */
    agent: string
    /**
     * Project namespace set at install (for example com.acme). The full name is namespace/agent.
     */
    namespace?: string
    /**
     * The folder under app/ that holds this agent, for grouping on the living view. Absent for an agent directly under app/agents/ and on an inlined sub-agent plan. The guard takes no decision on it.
     */
    module?: string
    /**
     * Agent version from agent.yaml. A run is pinned to the version it started on.
     */
    version: string
    /**
     * Human title for the living view.
     */
    title?: string
    input?: Schema
    output?: Schema1
    outputReads?: Reads
    budget?: Budget
    /**
     * How many seconds a wait may last inside one invocation before the run parks and a one-time wake resumes it (baori.park_threshold_seconds). The guard takes 30 when absent.
     */
    parkThreshold?: number
    /**
     * The time profile of baori.config.ts (baori.profile). test-fast: a ceiling of 60 s, slices of 45 s, a checkpoint every 5 s and a park threshold of 2 s. Absent for normal time.
     */
    profile?: 'test-fast'
    /**
     * How many days a run's working files are kept after it is resolved (baori.run_folder_days): finished, or a failed or parked run once it leaves that status. INDEX.md and NOTES.md follow the run record. The guard takes 14 when absent.
     */
    runFolderDays?: number
    /**
     * A duration such as 5s, 10m, 2d, 1w.
     */
    modelCallback?: string
    risk?: Risk
    /**
     * Whether the run's content (its input, prompts, answers and outputs) may leave in trace spans and in run.started. Compiled from the agent's data.captureContent; absent means off.
     */
    captureContent?: boolean
    manifest?: PlanManifest
    connections?: ConnectionGrants
    memory?: MemoryGrants
    knowledge?: KnowledgeGrants
    crypto?: CryptoSetting
    steps: Steps
    onFailed?: FailureAction1
    /**
     * Extension key for packages.
     */
    metadata?: {
      [k: string]: unknown
    }
  }
}
export type ShortName = string
/**
 * A flow line that reaches a memory: .recall, .remember or .forget. The guard does the work: it stamps the tenant, keys the subject, merges, counts, appends, caps, labels trust, encrypts personal fields and dates the record. The worker only maps the about and with parts.
 */
export type MemoryStep = Common & {
  kind: 'memory'
  /**
   * The memory by its grant name.
   */
  memory: string
  /**
   * Recall returns the record with the shape's defaults filled in, remember merges fields and returns nothing, forget removes the subject's record.
   */
  verb: 'recall' | 'remember' | 'forget'
  /**
   * The kind of subject the memory is about, from the class. Absent for a memory with no subject: one record for the whole installation.
   */
  subjectKind?: string
  aboutReads?: Reads4
  fields?: FieldNames
  increment?: FieldNames1
  append?: FieldNames2
  shape?: Schema4
  /**
   * How many days a record is kept after its last write. Reading does not extend it. Absent means kept until forgotten.
   */
  keepDays?: number
  /**
   * The size cap of one stored record in KB, envelope included. A write past it is refused, never cut. Default 2.
   */
  maxKb?: number
  /**
   * One sentence saying why the memory exists, for the evidence pack.
   */
  purpose?: string
}
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads4 = string[]
/**
 * The fields this line touches: those remember writes through .with, or those recall returns.
 */
export type FieldNames = string[]
/**
 * Number fields remember counts up by one, atomically. An incremented field is always trusted.
 */
export type FieldNames1 = string[]
/**
 * List fields remember appends to, capped at the shape's maximum, each item dated by the guard.
 */
export type FieldNames2 = string[]
/**
 * A flow line that searches a knowledge set: .search(...).for(...). The guard searches, fills the budget with whole passages, and marks everything it returns untrusted.
 */
export type KnowledgeStep = Common & {
  kind: 'knowledge'
  /**
   * The knowledge set by its grant name.
   */
  set: string
  verb: 'search'
  forReads: Reads5
  /**
   * The kind of subject a filtered search is limited to, when the line says .about().
   */
  subjectKind?: string
  aboutReads?: Reads6
  /**
   * The set's data class, the default for every source and document in it. Default internal.
   */
  dataClass?: 'public' | 'internal' | 'personal' | 'secret'
  /**
   * Where the set's documents come from, as the class names them in from.
   *
   * @minItems 1
   */
  sources?: [KnowledgeSource, ...KnowledgeSource[]]
  /**
   * The budget of one search in KB. Default 2.
   */
  maxKb?: number
  /**
   * The embedding model pinned to the set. Changing it means a planned re-read, never a silent switch. Absent means search by words only.
   */
  embedding?: string
  /**
   * Shaping by a model is switched on for this set. Off by default: code shapes the result.
   */
  modelShaping?: boolean
  /**
   * The model list of config/models.ts that shapes the result when modelShaping is on. The build refuses an unknown list.
   */
  shapingModels?: string
  /**
   * How a question is answered: source asks each connection source's own search and reads only what matched, cut and ranked into the budget; left out, the knowledge index the sync fills.
   */
  search?: 'source'
  /**
   * A personal set may use the embedding model, after the sync report flags the possible personal data and the go-ahead is given. Off by default: a personal set searches by words only.
   */
  personalEmbedding?: boolean
  /**
   * One sentence saying why the set exists, for the evidence pack.
   */
  purpose?: string
}
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads5 = string[]
/**
 * Context paths a mapping or condition reads, for example input.orderId or order.total. Recorded by the compiler, drawn by the living view as data lines.
 */
export type Reads6 = string[]
export type ParallelStep = Common & {
  kind: 'parallel'
  steps: Steps1
}
/**
 * @minItems 1
 */
export type Steps1 = [Step, ...Step[]]
export type SequenceStep = Common & {
  kind: 'sequence'
  steps: Steps1
}
/**
 * A for each loop: the same steps over every item of a list, each item its own result and no item looking at another, so items may run in lanes. The list comes from the line's list mapping, whose context paths are in 'reads', or from a connector read tool read page by page. Its output is the list of item results in source order.
 */
export type EachStep = Common & {
  kind: 'each'
  itemKey?: ItemKey
  /**
   * A connector read tool that gives the list page by page, instead of a list mapping. The guard keeps the bookmark; the developer never sees pages.
   */
  tool?: string
  /**
   * Reserved. The framework never writes it: the slice policy decides the lanes.
   */
  concurrency?: number
  steps: Steps1
}
/**
 * The item field that names an item in its results, its checkpoint and its action id (.keyedBy). Absent: the item's position in its source, stable because the source is read in order from a bookmark.
 */
export type ItemKey = string
/**
 * A loop that goes through a list in order, carrying something along: one lane, one item at a time, each item seeing the value the item before it left. The list comes from the line's list mapping, whose context paths are in 'reads', or from a connector read tool. Its output is the last carried value.
 */
export type ReduceStep = Common & {
  kind: 'reduce'
  itemKey?: ItemKey
  /**
   * A connector read tool that gives the list page by page, instead of a list mapping.
   */
  tool?: string
  /**
   * The carried value before the first item.
   */
  start?:
    | {
        [k: string]: unknown
      }
    | unknown[]
    | string
    | number
    | boolean
    | null
  steps: Steps1
}
/**
 * Research in rounds of fan-out and join (B16). Its three steps are, in order, the breakdown, which turns the question into small questions; the branch, which answers one small question and runs once per small question in lanes; and the join, which takes every answer and every gap and gives the answer, or asks another round with { again: true }. The question is the context path in 'reads'. A branch that fails or passes its deadline leaves a named gap: its question and the reason. The rounds cap, the branches cap or a spent budget ends it with the answer so far and its gaps. Its output is { answer, gaps, rounds }.
 */
export type ResearchStep = Common & {
  kind: 'research'
  /**
   * The most rounds of breakdown, branches and join.
   */
  rounds: number
  /**
   * The most branches over every round; a small question past it is a gap.
   */
  branches: number
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  branchWithin: string
  steps: Steps2
}
/**
 * @minItems 1
 * @maxItems 3
 */
export type Steps2 = [Step] | [Step, Step] | [Step, Step, Step]

/**
 * The compiled plan of one agent: what the runtime runs, what the living view draws. Produced by the build from the agent's classes, its flow and agent.yaml; never written by hand in a project. Every field here is something the runtime enforces or the view shows.
 */
export interface Plan {
  /**
   * Plan format version.
   */
  plan: 1
  /**
   * The agent's short name, as written in agent.yaml.
   */
  agent: string
  /**
   * Project namespace set at install (for example com.acme). The full name is namespace/agent.
   */
  namespace?: string
  /**
   * The folder under app/ that holds this agent, for grouping on the living view. Absent for an agent directly under app/agents/ and on an inlined sub-agent plan. The guard takes no decision on it.
   */
  module?: string
  /**
   * Agent version from agent.yaml. A run is pinned to the version it started on.
   */
  version: string
  /**
   * Human title for the living view.
   */
  title?: string
  input?: Schema
  output?: Schema1
  outputReads?: Reads
  budget?: Budget
  /**
   * How many seconds a wait may last inside one invocation before the run parks and a one-time wake resumes it (baori.park_threshold_seconds). The guard takes 30 when absent.
   */
  parkThreshold?: number
  /**
   * The time profile of baori.config.ts (baori.profile). test-fast: a ceiling of 60 s, slices of 45 s, a checkpoint every 5 s and a park threshold of 2 s. Absent for normal time.
   */
  profile?: 'test-fast'
  /**
   * How many days a run's working files are kept after it is resolved (baori.run_folder_days): finished, or a failed or parked run once it leaves that status. INDEX.md and NOTES.md follow the run record. The guard takes 14 when absent.
   */
  runFolderDays?: number
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  modelCallback?: string
  risk?: Risk
  /**
   * Whether the run's content (its input, prompts, answers and outputs) may leave in trace spans and in run.started. Compiled from the agent's data.captureContent; absent means off.
   */
  captureContent?: boolean
  manifest?: PlanManifest
  connections?: ConnectionGrants
  memory?: MemoryGrants
  knowledge?: KnowledgeGrants
  crypto?: CryptoSetting
  steps: Steps
  onFailed?: FailureAction1
  /**
   * Extension key for packages.
   */
  metadata?: {
    [k: string]: unknown
  }
}
/**
 * JSON Schema of the run input.
 */
export interface Schema {
  [k: string]: unknown
}
/**
 * JSON Schema of the run output.
 */
export interface Schema1 {
  [k: string]: unknown
}
/**
 * The top envelope: the total this agent may spend.
 */
export interface Budget {
  run?: Envelope
  month?: Envelope
  /**
   * Opt-in: at its run or month money or token budget the run waits for a person who can raise the limit or stop it, instead of failing. Without it the run fails at its budget.
   */
  park?: {
    most: Envelope1
    /**
     * A duration such as 5s, 10m, 2d, 1w.
     */
    wait: string
  }
}
/**
 * A budget envelope. A child envelope can never exceed the envelope it sits in.
 */
export interface Envelope {
  money?: Money
  tokens?: number
  steps?: number
  time?: Duration
}
export interface Money {
  amount: number
  currency: string
}
/**
 * A budget envelope. A child envelope can never exceed the envelope it sits in.
 */
export interface Envelope1 {
  money?: Money
  tokens?: number
  steps?: number
  time?: Duration
}
/**
 * The agent's promise, copied from agent.yaml by the compiler. Set on the top-level plan only; an inlined sub-agent plan carries none.
 */
export interface PlanManifest {
  /**
   * One sentence: what the agent does.
   */
  job: string
  owner?: {
    team?: string
    person?: string
  }
  success?: string[]
  never?: string[]
  riskDrivers?: string[]
  disclosure?: PlanDisclosure
}
/**
 * Whether the agent says it is an AI, and in which words. Absent in a plan an older build wrote, which the guard adds no sentence for.
 */
export interface PlanDisclosure {
  on: boolean
  /**
   * The words the guard says, set when it is on: baori's own sentence, or the project's from baori.config.ts, one per language in order.
   */
  sentence?: string
  /**
   * Why an agent that talks to people says nothing, when agent.yaml turns the sentence off.
   */
  warning?: string
}
/**
 * The project's stricter crypto setting, compiled from defineConfig crypto after the compiler checked it is only stricter than the shipped crypto suite (D179). The guard applies it: a higher floor to suite version agreement, shorter key change periods and two locks on request signatures. Absent means the suite's own values.
 */
export interface CryptoSetting {
  /**
   * The lowest suite version this project accepts from another server, YYYY.MM; never below the suite's floor.
   */
  floor?: string
  /**
   * How many locks a request signature carries: 2 adds the second long-lived algorithm to request signatures.
   */
  requestLocks?: 1 | 2
  /**
   * Shorter key change periods.
   */
  rotation?: {
    /**
     * A key change period in days, such as 30d; never longer than the suite's.
     */
    serverKey?: string
    /**
     * A key change period in days, such as 30d; never longer than the suite's.
     */
    memoryKey?: string
  }
}
export interface Common {
  id: StepId
  kind: string
  /**
   * The sentence the living view shows for this step.
   */
  title?: string
  reads?: Reads1
  condition?: Condition
  /**
   * A failure gives undefined and the flow goes on (.optional, .orContinue).
   */
  optional?: boolean
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  after?: string
  /**
   * The fallback: a step run under this step's key when this step has failed (.orUse).
   */
  orUse?: Step
  otherwise?: FailureAction
  budget?: Envelope
  retry?: Retry
  timeout?: Duration
  risk?: Risk
  /**
   * This step reads content from outside; its output is marked untrusted and stays so down the chain.
   */
  untrusted?: boolean
  tags?: string[]
  metadata?: {
    [k: string]: unknown
  }
  /**
   * True when the compiler knows the recorded reads may be incomplete (a short-circuit or an untracked call); the view marks the step 'reads may be incomplete'.
   */
  readsPartial?: boolean
}
/**
 * Run only when true, otherwise skip and continue (.when).
 */
export interface Condition {
  reads: Reads1
  /**
   * The human sentence, given by the developer or derived from the reads: 'unless type is refund'.
   */
  label?: string
  check?: ConditionCheck
}
/**
 * The condition as data, when its source is one read, one comparison and one literal, so the guard can check a false itself. It evaluates this and never the code.
 */
export interface ConditionCheck {
  /**
   * The context path the condition reads: order.total.
   */
  read: string
  op: '>' | '>=' | '<' | '<=' | '===' | '!=='
  /**
   * What the read is compared with.
   */
  value: number | string | boolean | null
}
/**
 * What happens when this step has failed and there is no fallback; default stop.
 */
export interface FailureAction {
  action: 'stop' | 'continue' | 'handover' | 'alert' | 'retryLater' | 'undo'
  /**
   * Team or person for handover.
   */
  to?: string
  via?: Via
  reason?: string
}
/**
 * Channels for alert.
 */
export interface Via {
  [k: string]: unknown
}
export interface Retry {
  tries?: number
  /**
   * Seconds to wait before each retry; the last value repeats.
   */
  backoff?: number[]
  timeout?: Duration
}
/**
 * A JSON Schema 2020-12 document. Properties may carry dataClass: public | internal | personal | secret. On the run input, a property may carry untrusted: true (ruling A): the compiler stamps it on every free-text field not marked trusted, and the guard marks that field's value untrusted wherever it flows. Ids, numbers and fixed choices carry no mark and are trusted.
 */
export interface Schema2 {
  [k: string]: unknown
}
/**
 * Separate policy for connecting to the system.
 */
export interface Retry1 {
  tries?: number
  /**
   * Seconds to wait before each retry; the last value repeats.
   */
  backoff?: number[]
  timeout?: Duration
}
/**
 * A JSON Schema 2020-12 document. Properties may carry dataClass: public | internal | personal | secret. On the run input, a property may carry untrusted: true (ruling A): the compiler stamps it on every free-text field not marked trusted, and the guard marks that field's value untrusted wherever it flows. Ids, numbers and fixed choices carry no mark and are trusted.
 */
export interface Schema3 {
  [k: string]: unknown
}
/**
 * Where the request goes; the console inbox is always included. A key naming a connection whose connector package declares an approval channel, such as slack, posts an answerable card there through the customer's own app; any other key is a notify-only outbox target.
 */
export interface Via1 {
  [k: string]: unknown
}
/**
 * Driver id to target, the Laravel way: { slack: '#support', email: 'finance@acme.example' }. Each driver declares the shape of its target.
 */
export interface Via2 {
  [k: string]: unknown
}
/**
 * What happens when a step gives up, a gate fails or a wait runs out.
 */
export interface FailureAction1 {
  action: 'stop' | 'continue' | 'handover' | 'alert' | 'retryLater' | 'undo'
  /**
   * Team or person for handover.
   */
  to?: string
  via?: Via
  reason?: string
}
/**
 * A JSON Schema 2020-12 document. Properties may carry dataClass: public | internal | personal | secret. On the run input, a property may carry untrusted: true (ruling A): the compiler stamps it on every free-text field not marked trusted, and the guard marks that field's value untrusted wherever it flows. Ids, numbers and fixed choices carry no mark and are trusted.
 */
export interface Schema4 {
  [k: string]: unknown
}
/**
 * One source of a knowledge set: a folder in the app, or a connection whose connector offers the source ability.
 */
export interface KnowledgeSource {
  kind: 'folder' | 'connection'
  /**
   * The folder path relative to the app, or the place inside the connection, such as a folder name.
   */
  location: string
  /**
   * The connection, for a connection source.
   */
  connection?: string
  /**
   * A class stricter than the set's. A looser one is refused.
   */
  dataClass?: 'public' | 'internal' | 'personal' | 'secret'
}

export type SchemaRef = string | Schema
/**
 * The connections from config/connections.ts this agent's tools may use, each as name:read or name:write. Read and write are separate grants. A tool whose connection is not granted at its access fails the build; a grant no tool uses warns.
 */
export type SecretName = string
/**
 * The knowledge sets this agent may search, each as name:read. A set searched in the flow but not granted fails the build; a grant no flow line uses warns.
 */
export interface AgentManifest {
  /**
   * Short name. The full name is <namespace>/<name>, the namespace is set once at install.
   */
  name: string
  version: string
  description?: string
  status?: 'draft' | 'built' | 'released' | 'retired'
  owner?: {
    team?: string
    person?: string
    alerts?: Via
  }
  /**
   * One sentence: what the agent does.
   */
  job: string
  users?: string[]
  /**
   * Success criteria from discovery; the first eval cases come from here.
   */
  success?: string[]
  /**
   * What the agent must never do.
   */
  never?: string[]
  /**
   * The A3 shape from discovery.
   */
  shape?: 'workflow' | 'agent' | 'single-call'
  /**
   * Sets the defaults for approvals, evals and autonomy.
   */
  risk: 'low' | 'medium' | 'high'
  riskDrivers?: string[]
  /**
   * Ways in. The files in entries/ register them; this list is the permission. chat and webhook are accepted and only warn until their entry API ships.
   */
  entry?: string[]
  input?: SchemaRef
  output?: SchemaRef
  connections?: ConnectionGrants
  /**
   * Each tool the agent may call. A tool used in code but missing here fails the build. A tool from a package carries one prefix: jira/search.
   */
  tools?: {
    [k: string]:
      | ('read' | 'write')
      | {
          access: 'read' | 'write'
          service?: string
          hosts?: string[]
          /**
           * Secrets this tool may use, on the hosts listed for each secret below.
           */
          secrets?: SecretName[]
          scopes?: string[]
          identity?: 'own' | 'user'
          risk?: 'low' | 'medium' | 'high'
          /**
           * The approval step that must pass before this tool runs, for example largeRefund.
           */
          approval?: string
          untrusted?: boolean
          /**
           * At most one of this write per these input fields, ever.
           */
          unique?: string[]
          idempotency?: {
            supported?: boolean
            /**
             * A duration such as 5s, 10m, 2d, 1w.
             */
            retention?: string
            scope?: 'account' | 'key' | 'global'
          }
          reconcile?: boolean
        }
  }
  /**
   * Each AI step the agent may run, with its model.
   */
  steps?: {
    [k: string]:
      | string
      | {
          model?: string
          skill?: string
          prompt?: string
          budget?: Envelope
        }
  }
  agents?: string[]
  /**
   * Tiers to pinned models, for example cheap: anthropic:claude-haiku-4-5. The key default is the fallback for every AI step.
   */
  models?: {
    [k: string]: string
  }
  data?: {
    in?: ('public' | 'internal' | 'personal' | 'secret')[]
    out?: ('public' | 'internal' | 'personal' | 'secret')[]
    region?: string
    /**
     * A duration such as 5s, 10m, 2d, 1w.
     */
    retention?: string
    /**
     * Whether telemetry keeps prompt and output text.
     */
    captureContent?: boolean
  }
  budget?: Budget
  /**
   * Per approval key: who, how many, and the channels as driver ids (email: true means the approver's own address). A channel key naming a connection whose connector package declares an approval channel, such as slack: '#refund-approvals', posts an answerable card there; any other key stays a notify-only target.
   */
  approvals?: {
    [k: string]: {
      /**
       * @minItems 1
       */
      approvers: [string, ...string[]]
      count?: number
      /**
       * Fields the approver may change. A name may be a dotted path such as meeting.start.
       */
      canChange?: string[]
      /**
       * How a changed value is checked, by canChange name: text, start or end.
       */
      changeKinds?: {
        [k: string]: 'text' | 'start' | 'end'
      }
      /**
       * A duration such as 5s, 10m, 2d, 1w.
       */
      remindAfter?: string
      /**
       * A duration such as 5s, 10m, 2d, 1w.
       */
      remindAgainAfter?: string
      /**
       * A duration such as 5s, 10m, 2d, 1w.
       */
      escalateAfter?: string
      escalateTo?: string[]
      /**
       * A duration such as 5s, 10m, 2d, 1w.
       */
      within?: string
      [k: string]: unknown
    }
  }
  /**
   * Per notification name: the channels as driver ids, for example { slack: '#support', email: finance@acme.example }.
   */
  notifications?: {
    [k: string]: {
      dataClasses?: ('public' | 'internal' | 'personal' | 'secret')[]
      [k: string]: unknown
    }
  }
  /**
   * Names only; the guard holds the values. The map form says which hosts each secret may be sent to.
   */
  secrets?:
    | SecretName[]
    | {
        [k: string]: {
          /**
           * @minItems 1
           */
          hosts?: [string, ...string[]]
        }
      }
  knowledge?: KnowledgeGrants
  memory?: MemoryGrants
  evals?: {
    reliability?: number
    /**
     * Folder of eval cases.
     */
    cases?: string
    /**
     * Digest of the last passing receipt.
     */
    receipt?: string
  }
  compliance?: {
    interactsWithPeople?: boolean
    /**
     * On by default when the agent interacts with people (EU AI Act Article 50).
     */
    aiDisclosure?: boolean
    generatesContent?: boolean
    markOutput?: boolean
  }
  /**
   * Extension key for packages.
   */
  metadata?: {
    [k: string]: unknown
  }
}
/**
 * Driver id to target, for example { slack: '#support-ai' }.
 */
/**
 * One event per line, in the AG-UI format: the AG-UI event types keep their names and fields, so existing agent screens connect unchanged; Baori's own events are AG-UI CUSTOM events with a dotted name. Every event carries runId and a trace context. The stream drives the living view, the run page, the client SDK and the broadcast drivers. Every step event carries the step's title, so a log line reads as the flow does.
 */
export type Event = {
  type: string
  /**
   * Milliseconds since the epoch (AG-UI).
   */
  timestamp: number
  runId: string
  /**
   * The conversation or ticket the run belongs to (AG-UI).
   */
  threadId?: string
  /**
   * Position in the run's stream, for resuming a subscription.
   */
  seq?: number
  trace?: Trace
  /**
   * AG-UI: the provider's original event, when there is one.
   */
  rawEvent?: {
    [k: string]: unknown
  }
  ref?: Reference
} & (
  | RunStarted
  | RunFinished
  | RunError
  | StepStarted
  | StepFinished
  | ToolCallStart
  | ToolCallArgs
  | ToolCallEnd
  | ToolCallResult
  | TextMessage
  | StateSnapshot
  | Custom
)
/**
 * The context paths the step read, so the view can light the data lines.
 */
export type Custom = {
  [k: string]: unknown
} & {
  type: 'CUSTOM'
  name:
    | 'approval.requested'
    | 'approval.reminded'
    | 'approval.escalated'
    | 'approval.answered'
    | 'gate.stopped'
    | 'cost.updated'
    | 'budget.stopped'
    | 'model.attempt'
    | 'data.flow'
    | 'guard.blocked'
    | 'notify.sent'
    | 'agent.started'
    | 'agent.finished'
    | 'wait.started'
    | 'wait.ended'
    | 'fallback.used'
    | 'approval.skipped'
    | 'write.sent'
    | 'write.reconciled'
    | 'run.parked'
    | 'approval.bound'
    | 'approval.refused'
    | 'approval.expired'
    | 'budget.raised'
    | 'budget.finish_allowed'
    | 'model.text'
    | 'connector.called'
    | 'approval.answer_refused'
    | 'memory.recalled'
    | 'memory.remembered'
    | 'memory.forgotten'
    | 'knowledge.searched'
    | 'knowledge.synced'
    | 'eval.scored'
    | 'control.applied'
    | 'model.mode'
    | 'loop.checkpoint'
    | 'work.near_ceiling'
    | 'loop.restarted'
    | 'research.round'
    | 'lesson.proposed'
    | 'lesson.answered'
    | 'lesson.applied'
    | 'lesson.rewrite_failed'
    | 'lesson.ticketed'
    | 'entry.undone'
    | 'picture.filed'
    | 'thing.stuck'
    | 'happening.unhandled'
  value: {
    [k: string]: unknown
  }
  /**
   * The person who settled an unknown write, on write.reconciled.
   */
  by?: string
}

/**
 * W3C trace context, so the same ids appear in the customer's OpenTelemetry tools.
 */
export interface Trace {
  traceId: string
  spanId: string
  parentSpanId?: string
}
/**
 * A reference to a large value: an event body over 8192 bytes travels as this reference, and an event carrying ref carries no inline large value.
 */
export interface Reference {
  /**
   * Where the content is read: /api/runs/{runId}/refs/{sha256}, through the front door with the same run permission check as the event stream.
   */
  href: string
  bytes: number
  sha256: string
  mediaType: string
}
export interface RunStarted {
  type: 'RUN_STARTED'
  agent: string
  version: string
  mode: 'fakes' | 'replay' | 'live'
  /**
   * The way in that started the run.
   */
  entry?: string
  actor: Actor
  /**
   * The run input, after validation. Omitted when captureContent is off.
   */
  input?: {
    [k: string]: unknown
  }
  /**
   * AG-UI requires it; the runtime generates one when the caller gives none.
   */
  threadId: string
  /**
   * What the calling app shows the person first: the sentence that says this is an AI agent. Set on the first run of a conversation, and on each run whose first contact cannot be proved.
   */
  disclosure?: string
}
/**
 * Who started the run, set by the guard alone: a named api key, the scheduler, a call with no key on a public route, the dev key in fakes mode, a person signed in through an issuer config/signin.ts lists (user), or an OAuth client carrying its person (client). Never the key or a token itself.
 */
export interface Actor {
  kind: 'api-key' | 'system' | 'none' | 'dev' | 'user' | 'client'
  /**
   * The key name, schedule:<agent> for the scheduler, or for a user or client the issuer's configured name and the subject joined by #, never an email.
   */
  name?: string
  /**
   * For a client, the OAuth client id the token names in client_id or azp.
   */
  client?: string
}
export interface RunFinished {
  type: 'RUN_FINISHED'
  outcome: 'completed' | 'stopped' | 'failed'
  /**
   * The run output (AG-UI result).
   */
  result?: {
    [k: string]: unknown
  }
  stoppedBy?: StepRef
  /**
   * Why the run stopped, as the flow says with .orStop(reason) on the line of that step. Absent when it says nothing.
   */
  reason?: string
  cost?: Cost
  durationMs?: number
}
/**
 * The step that stopped the run: a gate, an approval or a step that failed.
 */
export interface StepRef {
  id: string
  /**
   * Dotted path from the top of the plan, for example fraud.velocity for a step inside a sub-agent.
   */
  path: string
  kind: string
  title?: string
  attempt?: number
}
export interface Cost {
  money?: Money
  tokensIn?: number
  tokensOut?: number
  cached?: boolean
  /**
   * Input tokens written to the prompt cache, priced at the cache-write rate and not counted in tokensIn.
   */
  cacheWriteTokens?: number
  /**
   * Input tokens read from the prompt cache, priced at the cache-read rate and not counted in tokensIn.
   */
  cacheReadTokens?: number
}
export interface RunError {
  type: 'RUN_ERROR'
  message: string
  code?: string
  step?: StepRef1
}
export interface StepRef1 {
  id: string
  /**
   * Dotted path from the top of the plan, for example fraud.velocity for a step inside a sub-agent.
   */
  path: string
  kind: string
  title?: string
  attempt?: number
}
export interface StepStarted {
  type: 'STEP_STARTED'
  /**
   * AG-UI: same as step.path.
   */
  stepName: string
  step: StepRef1
  input?: unknown
  reads?: Reads
  /**
   * True when the recorded reads may be incomplete, as on the plan step.
   */
  readsPartial?: boolean
}
export interface StepFinished {
  type: 'STEP_FINISHED'
  stepName: string
  step: StepRef1
  status: 'done' | 'failed' | 'skipped' | 'stopped' | 'waiting' | 'unknown' | 'parked'
  output?: unknown
  error?: string
  durationMs?: number
  cost?: Cost
  untrusted?: boolean
}
export interface ToolCallStart {
  type: 'TOOL_CALL_START'
  toolCallId: string
  toolCallName: string
  parentMessageId?: string
  step?: StepRef1
  service?: string
  access?: 'read' | 'write'
}
export interface ToolCallArgs {
  type: 'TOOL_CALL_ARGS'
  toolCallId: string
  delta: string
}
export interface ToolCallEnd {
  type: 'TOOL_CALL_END'
  toolCallId: string
}
export interface ToolCallResult {
  type: 'TOOL_CALL_RESULT'
  toolCallId: string
  messageId: string
  /**
   * The result as a JSON string (AG-UI carries text).
   */
  content: string
  role?: 'tool'
}
export interface TextMessage {
  type: 'TEXT_MESSAGE_START' | 'TEXT_MESSAGE_CONTENT' | 'TEXT_MESSAGE_END'
  messageId: string
  role?: string
  delta?: string
}
export interface StateSnapshot {
  type: 'STATE_SNAPSHOT'
  /**
   * The run context so far: input and every finished step's output. Sent on subscribe so a late screen catches up.
   */
  snapshot: {
    [k: string]: unknown
  }
}

/**
 * Every way into the project's agents, compiled from entries/*.ts by the build. The guard routes, checks keys and signatures and fires schedules from this document alone; an agent with no route here cannot be reached from outside.
 */
export interface Entries {
  /**
   * Entries format version.
   */
  entries: 1
  /**
   * Every way in, sorted by kind, address and agent.
   */
  routes: Route[]
  /**
   * Where a finished run's outcome may be sent, by address name. A caller picks one by name with the Baori-Deliver-To header; left out when the project declares none.
   */
  deliveries?: {
    [k: string]: Delivery
  }
}
export interface Route {
  /**
   * How a caller, a signed delivery or the clock reaches the agent; a sync route is the clock syncing a knowledge set the agent searches, its embeddings counted against the agent's month budget.
   */
  kind: 'http' | 'mcp' | 'schedule' | 'sync' | 'webhook'
  /**
   * For a webhook: the sender it is named for, as in webhook:<source> in agent.yaml.
   */
  source?: string
  /**
   * For a sync route: the knowledge set the clock syncs, by its grant name.
   */
  set?: string
  /**
   * Where it is reached: the http path, /mcp, /webhooks/<source>, or the schedule in words for a schedule or sync route.
   */
  address: string
  /**
   * The agent's short name, as in agent.yaml.
   */
  agent: string
  /**
   * The folder under app/ that holds the agent, when it has one.
   */
  module?: string
  /**
   * The entries file that registered the route, relative to the project root.
   */
  file: string
  /**
   * The prefix of the group the route was registered in.
   */
  group?: string
  auth: Auth
  /**
   * True when the route was marked .public(): it accepts a call with no key from this machine only.
   */
  public: boolean
  rateLimit?: RateLimit
  schedule?: Schedule
  signing?: RouteSigning
  events?: RouteEvents
  /**
   * How many seconds a repeated call or delivery answers the run it first started. The guard keeps 3 days when a route states none.
   */
  repeatWindow?: number
}
export interface Auth {
  /**
   * Who may call: a caller with a key, anyone on this machine for a public route, a sender whose signature verifies under a connection, a person whose token an issuer config/signin.ts lists for the route's group signs (user), or an OAuth client whose access token for the guard's resource address carries its person (client).
   */
  kind: 'api-key' | 'none' | 'signature' | 'user' | 'client'
  /**
   * The group a key's <group>:* permission names, from by: 'api-key:<group>'.
   */
  scope?: string
  /**
   * For a signature: the connection whose signing secret verifies the delivery.
   */
  connection?: string
}
/**
 * A token bucket per caller per route: it holds burst tokens, count when burst is absent, and refills count tokens per span. A webhook counts per source.
 */
export interface RateLimit {
  count: number
  per: 'sec' | 'min' | 'hour' | 'day'
  /**
   * How many calls may come at once; at least the count.
   */
  burst?: number
}
/**
 * When the clock starts the agent.
 */
export interface Schedule {
  cadence:
    | 'daily'
    | 'weekdays'
    | 'mondays'
    | 'tuesdays'
    | 'wednesdays'
    | 'thursdays'
    | 'fridays'
    | 'saturdays'
    | 'sundays'
    | 'hourly'
    | 'everyMinutes'
    | 'monthlyOnLastDay'
  /**
   * For everyMinutes: the minutes between firings, a divisor of 60.
   */
  every?: 1 | 2 | 3 | 4 | 5 | 6 | 10 | 12 | 15 | 20 | 30 | 60
  hour?: number
  minute?: number
  /**
   * An IANA time zone; UTC when the schedule names none.
   */
  zone: string
}
/**
 * How the guard verifies a webhook delivery, copied from its connection. It names the env key of the signing secret, never its value.
 */
export interface RouteSigning {
  scheme:
    | 'stripe'
    | 'slack'
    | 'hmac-sha256'
    | 'hubspot-v3'
    | 'github'
    | 'ed25519'
    | 'hint'
    | 'twilio'
    | 'secret-header'
  connection: string
  /**
   * The env key the guard reads the signing secret from.
   */
  secret?: string
  /**
   * How many seconds a delivery's timestamp may be from now, either way.
   */
  tolerance: 300
  deliveryId: DeliveryId
  account?: SigningAccount
  signatureHeader?: string
  timestampHeader?: string
  encoding?: 'hex' | 'base64'
  /**
   * The hash of the hmac-sha256 scheme's HMAC. Left out, sha256; sha1 only for a vendor that offers nothing stronger.
   */
  algorithm?: 'sha256' | 'sha1'
  /**
   * How the hmac-sha256 scheme's signing secret is written in its env key: base64 when the vendor keys its HMAC with the decoded bytes of a base64 secret, as Airtable's macSecret. Left out, the text as it is.
   */
  secretEncoding?: 'base64'
  /**
   * The text the vendor writes before the signature in its header, such as sha1=. Left out, none.
   */
  prefix?: string
  /**
   * For the ed25519 scheme: the vendor's published Ed25519 public key, PEM or the base64 of its DER form, used when the env key secret names holds no value. A public key, never a secret.
   */
  publicKey?: string
  /**
   * False when the vendor signs the raw body only, with no timestamp, so a repeat is refused by its delivery id alone. Left out, true.
   */
  timestamp?: boolean
  listed?: SigningListed
  /**
   * For the hint scheme only: the read tool of the package that fetches the item a notice names. The notice is never trusted: the run gets only the id its delivery id field carries, and fetches the item with this tool before acting on it.
   */
  fetch?: string
  /**
   * For the hint scheme only: the fields of the fetched item that tell its state, one dot for each nested object, such as a payment's status. The guard fetches the item with the fetch tool before it claims a repeat record, and keys the repeat on the id and these values, so a notice for an item in a state already seen starts no second run, a notice whose fetch fails records nothing, and a forged notice cannot use up the record of a later change.
   *
   * @minItems 1
   */
  state?: [string, ...string[]]
  /**
   * Where a sender nests its events in one JSON object, as Meta does under entry[].changes[].value: the keys walked from the body, an array at any step walked item by item, the lists of the object reached whose items are the events, and the fields of that object each event carries with it. A delivery whose lists hold no event is answered and starts nothing.
   */
  items?: {
    /**
     * @minItems 1
     * @maxItems 8
     */
    path:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @minItems 1
     * @maxItems 8
     */
    lists:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @maxItems 8
     */
    keep?:
      | []
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
  }
  /**
   * The env key of the token a sender's one-time subscribe check presents, as Meta's GET with hub.mode, hub.verify_token and hub.challenge does. The guard answers the challenge only when the token matches; the key is listed under env too, never its value.
   */
  verifyToken?: string
}
/**
 * Where a delivery carries its id: a header, or a top-level field of the JSON body.
 */
export interface DeliveryId {
  header?: string
  field?: string
  /**
   * A second top-level field whose value joins the id after a colon when it holds one, for a sender that reuses one id for each status of a message, such as Meta's status id with its status. With a field, a header named too joins the id after a colon before it, when it holds one, for a sender whose own delivery id names only the second it was sent in, such as WooCommerce's resource id with its topic and date_modified_gmt.
   */
  with?: string
}
/**
 * The vendor account a signed delivery must come from: the field of each event that names it, one dot for each nested object, and the connection's own account id.
 */
export interface SigningAccount {
  field: string
  id: string
}
/**
 * The values a signed delivery's event must name in its field, or it is answered and starts nothing.
 */
export interface SigningListed {
  field: string
  /**
   * @minItems 1
   */
  values: [string, ...string[]]
}
/**
 * How the guard splits a verified delivery into events, and the events this route subscribes to.
 */
export interface RouteEvents {
  type: EventType
  id: DeliveryId
  occurredAt?: EventTime
  /**
   * The events this route subscribes to with .on, by name, each with the shape its connector declares. Each matching event starts one run of the agent.
   */
  on: {
    [k: string]: EventShape
  }
}
/**
 * Where an event names its type: a top-level field or a header, then an action field joined with a dot when one is named, with a prefix the vendor puts before every type taken off.
 */
export interface EventType {
  field?: string
  header?: string
  action?: string
  prefix?: string
  /**
   * The type of every event whose field holds a value, such as Twilio's status callback, which names the status in MessageStatus. Named with absent, the field's value is not the type.
   */
  present?: string
  /**
   * The type of every event whose field is missing or empty, such as Twilio's incoming message, which names no status.
   */
  absent?: string
}
/**
 * The top-level field that says when the event happened, in milliseconds or seconds since 1970 or as an ISO 8601 time.
 */
export interface EventTime {
  field: string
  unit: 'ms' | 's' | 'iso'
}
/**
 * The shape of one event as a JSON Schema object: the fields it must carry and what each holds. It never closes the object, so a field the vendor adds later still passes.
 */
export interface EventShape {
  type: 'object'
  description?: string
  required: string[]
  properties: {
    [k: string]: {
      [k: string]: unknown
    }
  }
}
/**
 * One delivery address: the https url the outcome is posted to and the env key of the secret it is signed with, never the secret's value. During a rotation it may also name the previous secret and when it stops signing; the two are given together.
 */
export interface Delivery {
  /**
   * The https url the outcome is posted to.
   */
  url: string
  /**
   * The env key the guard reads the delivery's signing secret from at send time.
   */
  secret: string
  /**
   * During a rotation, the env key of the secret being retired, never its value. Given only with previousUntil.
   */
  previousSecret?: string
  /**
   * When the previous secret stops signing: the guard signs with both until then, at most 30 days ahead. Given only with previousSecret.
   */
  previousUntil?: string
}

/**
 * The api keys of a project, kept in .baori/keys.json by baori key:create. Only a SHA-256 hash of each key is kept; the key itself is printed once and never stored.
 */
export interface Keys {
  keys: Key[]
}
export interface Key {
  /**
   * The name the key travels under in run records, logs and c.actor.
   */
  name: string
  /**
   * The SHA-256 of the key, as lowercase hex.
   */
  hash: string
  /**
   * <agent>:run, <group>:*, operator or personal-data.
   *
   * @minItems 1
   */
  permissions: [string, ...string[]]
  /**
   * When the key stops working. Absent means it never expires.
   */
  expires?: string
}

/**
 * A plain setting value.
 */
export type Plain =
  | string
  | number
  | boolean
  | Plain[]
  | {
      [k: string]: Plain
    }

/**
 * Every connection of the project, compiled from config/connections.ts by the build. It holds the driver, the plain settings, the names of the env keys and the hosts of each connection, never a value read through env() and never an env() fallback. The guard and baori doctor read this document alone.
 */
export interface Connections {
  /**
   * Connections format version.
   */
  format: 1
  /**
   * Each connection by name, sorted.
   */
  connections: {
    [k: string]: Connection
  }
}
/**
 * One named, configured instance of a driver.
 */
export interface Connection {
  /**
   * The driver: a built-in one (fakes, http, mcp, openapi, otlp, webhook, postgres, mysql) or the driver id of an installed driver package. A postgres connection is a database the guard can keep its store in, named by config/store.ts; its url is read through env() only. A mysql connection declares statements a connector package runs; its dsn is read through env() only. An otlp connection is the one trace collector the guard exports to: its url is a plain setting whose host joins the hosts, and its auth headers are read through env() only.
   */
  driver: string
  /**
   * The plain settings, every value read through env() left out.
   */
  settings: {
    [k: string]: Plain
  }
  /**
   * The env keys the connection reads, sorted by setting.
   */
  env: EnvKey[]
  /**
   * The only hosts the connection may reach, normalised and matched by exact name. An http connection names them; an mcp connection adds the host of its address, and an openapi or connector connection the hosts of its API description.
   */
  hosts?: string[]
  signing?: ConnectionSigning
  signIn?: ConnectionSignIn
  /**
   * True when the connection belongs to the end user: its person sign-in is kept per tenant and actor, and a call uses the run's actor's token only.
   */
  endUser?: boolean
  source?: ConnectionSource
  /**
   * Fixed request headers the package declares for every live call. Never a credential.
   */
  headers?: {
    [k: string]: string
  }
  /**
   * The https base address of an openapi or connector package connection's live calls, from its API description.
   */
  server?: string
  live?: LivePolicy
  mail?: ConnectionMail
  postgres?: ConnectionPostgres
  mysql?: ConnectionMysql
}
/**
 * One setting read from the environment: where it sits, the key name and whether env() gave a fallback. The fallback value itself is never written.
 */
export interface EnvKey {
  /**
   * The dotted path of the setting, such as token or auth.token.
   */
  setting: string
  key: string
  fallback: boolean
}
/**
 * How a webhook signed for this connection is verified. It holds names only: the env key of the signing secret, never its value.
 */
export interface ConnectionSigning {
  scheme:
    | 'stripe'
    | 'slack'
    | 'hmac-sha256'
    | 'hubspot-v3'
    | 'github'
    | 'teams'
    | 'ed25519'
    | 'hint'
    | 'twilio'
    | 'secret-header'
  /**
   * The env key the guard reads the signing secret from.
   */
  secret?: string
  deliveryId: DeliveryId
  account?: SigningAccount
  signatureHeader?: string
  timestampHeader?: string
  encoding?: 'hex' | 'base64'
  /**
   * The hash of the hmac-sha256 scheme's HMAC. Left out, sha256; sha1 only for a vendor that offers nothing stronger.
   */
  algorithm?: 'sha256' | 'sha1'
  /**
   * How the hmac-sha256 scheme's signing secret is written in its env key: base64 when the vendor keys its HMAC with the decoded bytes of a base64 secret, as Airtable's macSecret. Left out, the text as it is.
   */
  secretEncoding?: 'base64'
  /**
   * The text the vendor writes before the signature in its header, such as sha1=. Left out, none.
   */
  prefix?: string
  /**
   * For the ed25519 scheme: the vendor's published Ed25519 public key, PEM or the base64 of its DER form, used when the env key secret names holds no value. A public key, never a secret.
   */
  publicKey?: string
  /**
   * False when the vendor signs the raw body only, with no timestamp, so a repeat is refused by its delivery id alone. Left out, true.
   */
  timestamp?: boolean
  listed?: SigningListed
  events?: ConnectionEvents
  /**
   * For the hint scheme only: the read tool of the package that fetches the item a notice names. The notice is never trusted: the run gets only the id its delivery id field carries, and fetches the item with this tool before acting on it.
   */
  fetch?: string
  /**
   * For the hint scheme only: the fields of the fetched item that tell its state, one dot for each nested object, such as a payment's status. The guard fetches the item with the fetch tool before it claims a repeat record, and keys the repeat on the id and these values, so a notice for an item in a state already seen starts no second run, a notice whose fetch fails records nothing, and a forged notice cannot use up the record of a later change.
   *
   * @minItems 1
   */
  state?: [string, ...string[]]
  /**
   * Where a sender nests its events in one JSON object, as Meta does under entry[].changes[].value: the keys walked from the body, an array at any step walked item by item, the lists of the object reached whose items are the events, and the fields of that object each event carries with it. A delivery whose lists hold no event is answered and starts nothing.
   */
  items?: {
    /**
     * @minItems 1
     * @maxItems 8
     */
    path:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @minItems 1
     * @maxItems 8
     */
    lists:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @maxItems 8
     */
    keep?:
      | []
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
  }
  /**
   * The env key of the token a sender's one-time subscribe check presents, as Meta's GET with hub.mode, hub.verify_token and hub.challenge does. The guard answers the challenge only when the token matches; the key is listed under env too, never its value.
   */
  verifyToken?: string
}
/**
 * Where a delivery carries its id: a header, or a top-level field of the JSON body.
 */
export interface ConnectionEvents {
  type: EventType
  id: DeliveryId
  occurredAt?: EventTime
  /**
   * Every event the connection's package declares, by its name, with its shape.
   */
  emits: {
    [k: string]: EventShape
  }
}
/**
 * Where an event names its type: a top-level field or a header, then an action field joined with a dot when one is named, with a prefix the vendor puts before every type taken off.
 */
export interface ConnectionSignIn {
  kind: 'key' | 'person' | 'client-credentials'
  header?: string
  prefix?: string
  basic?: boolean
  path?: boolean
  sigv4?: string
  authorize?: string
  token?: string
  scopes?: string[]
  scope?: string
  picker?: boolean
  revoke?: string
  revokeMethod?: 'POST' | 'DELETE'
  revokeAuth?: 'client-basic'
  tokenScope?: boolean
  grantedScope?: 'space' | 'comma' | 'entra'
  rotatesRefresh?: boolean
  query?: string
  expires?: number
}
/**
 * The source ability of the connection's package: the read tool listing changes since a resume marker and the read tool reading one document, with the fields each uses.
 */
export interface ConnectionSource {
  changes: {
    tool: string
    marker: string
    next: string
    items: string
    id: string
    deleted: string
    name?: string
    media?: string
    done?: string
    location?: string
    full?: boolean
  }
  search?: {
    tool: string
    query: string
    items: string
    id: string
    location?: string
    template?: string
  }
  read: {
    tool: string
    id: string
    body?: string
    media?: string
    location?: string
    export?: {
      tool: string
      id: string
      type: string
    }
    /**
     * How the read tool's answer is paged and nested, for a far side such as Notion that gives a document as a list of blocks: the input field a cursor is sent in, the answer field that holds the next one, the block field that says a block has children, read with the same tool by the block's id, the most list calls one document may take, a rate-limited retry counted as one, and the most levels of blocks read. A document cut at either bound is named in the sync report and the sync goes on.
     */
    pages?: {
      cursor: string
      next: string
      children: string
      calls: number
      depth: number
    }
  }
  server?: string
}
/**
 * The connection's live call policy. Every key is optional, and a missing one keeps its safe default: a 30s attempt never past the step's deadline, 2 read retries, a 1 MiB answer, port 443 and no idempotency header.
 */
export interface LivePolicy {
  /**
   * A duration such as 5s, 10m, 2d, 1w.
   */
  timeout?: string
  retries?: number
  maxAnswer?: number
  /**
   * @minItems 1
   */
  ports?: [number, ...number[]]
  idempotencyHeader?: string
}
/**
 * The mail endpoints of a mail package connection: the SMTP server it sends through and the IMAP server it reads, each a host, a port and a TLS mode, implicit TLS or a STARTTLS upgrade that must complete, and the one fixed From address. The username and password are read through env(), unless the connection signs in on a hosted per-person sign-in named in provider.
 */
export interface ConnectionMail {
  smtp: MailEndpoint
  imap: MailEndpoint
  /**
   * The hosted per-person sign-in the connection uses, as its package names it, such as gmail or microsoft365: the person signed in on the guard's sign-in page, their access token sent with SASL XOAUTH2 only after TLS. Left out, the username and password are read through env().
   */
  provider?: string
  from: string
}
export interface MailEndpoint {
  host: string
  port: number
  tls: 'implicit' | 'starttls'
}
/**
 * The one database a postgres connection with statements reaches: the host and the port its url must name. The fence dials only this host and port, at any address it answers, public, private or this machine. The url, with its password, is read through env() only.
 */
export interface ConnectionPostgres {
  host: string
  port: number
}
/**
 * The one database a mysql connection reaches: the host and the port its dsn must name. The fence dials only this host and port, at any address it answers, public, private or this machine. The dsn, with its password, is read through env() only.
 */
export interface ConnectionMysql {
  host: string
  port: number
}

/**
 * The project's models, compiled from config/models.ts by the build. Each model name agent.yaml uses maps to an ordered list of pinned provider models, tried in that order, with the connection each is called through and its price. It also holds the prompt text of each AI step. It never holds a key or a value read through env().
 */
export interface Models {
  /**
   * The models format version. The guard reads only the format it was built for.
   */
  format: 1
  /**
   * Each model name, such as cheap or strong, with its models in fallback order.
   */
  models: {
    /**
     * @minItems 1
     */
    [k: string]: [Model, ...Model[]]
  }
  /**
   * The prompt text of each AI step that names a prompt file, by the step's name.
   */
  prompts: {
    [k: string]: string
  }
  /**
   * The embedding models knowledge sets are pinned to, by driver:model. Only the guard calls them; the worker never holds their key.
   */
  embeddings?: {
    [k: string]: Embedding
  }
}
/**
 * One pinned provider model.
 */
export interface Model {
  /**
   * The model driver, such as anthropic.
   */
  driver: string
  /**
   * The connection from config/connections.ts the call goes through.
   */
  connection: string
  /**
   * The pinned provider model id. The build and the guard refuse a -latest alias.
   */
  model: string
  /**
   * The most output tokens one call may give.
   */
  maxTokens: number
  price: Price
}
/**
 * The price of a million tokens in and out, in the agent's budget currency, and of a million tokens written to and read from the prompt cache when the driver caches.
 */
export interface Price {
  in: number
  out: number
  currency: string
  /**
   * A million input tokens written to the prompt cache. Without it they cost the in price.
   */
  cacheWrite?: number
  /**
   * A million input tokens read from the prompt cache. Without it they cost the in price.
   */
  cacheRead?: number
}
/**
 * One pinned embedding model: where it is called, the size of its vectors and its input price per million tokens.
 */
export interface Embedding {
  /**
   * The model driver, such as openai.
   */
  driver: string
  /**
   * The connection the model is called through.
   */
  connection: string
  /**
   * The provider's pinned embedding model id.
   */
  model: string
  /**
   * The size of every vector the model gives.
   */
  dimensions: number
  /**
   * What a million input tokens cost.
   */
  price: {
    in: number
    currency: string
  }
}

/**
 * The sha256 of the canonical JSON of the tool's name, description and schemas.
 */
export type Hash = string
/**
 * Where the From of a write that addresses people comes from, shown on its approval card: a setting of the compiled connection by dotted path, such as mail.from, an input field by dotted path, or the account signed in to the connection.
 */
export type Sender =
  | {
      connection: string
    }
  | {
      field: string
    }
  | {
      signedIn: true
    }
/**
 * The type of a statement parameter or column: text, integer, bigint, numeric, boolean, date, timestamptz, uuid and jsonb for Postgres; text, integer, bigint, decimal, double, boolean, date, datetime, bit, binary and json for MySQL.
 */
export type SqlType =
  | 'text'
  | 'integer'
  | 'bigint'
  | 'numeric'
  | 'boolean'
  | 'date'
  | 'timestamptz'
  | 'uuid'
  | 'jsonb'
  | 'decimal'
  | 'double'
  | 'datetime'
  | 'bit'
  | 'binary'
  | 'json'
/**
 * The input field whose words may reach a person, by its dotted path, where the vendor's description does not show that they do. The guard adds nothing there, and the build names the write with the sentence to put in it. A write that has says needs none.
 */
export type MaySay = string

/**
 * Every connector tool of the project, compiled by the build from the pinned tool lists of mcp connections, the API descriptions of openapi connections and the connector packages. The compiler, the worker, baori doctor and the guard read this document. It never holds a key, a token or a value read through env().
 */
export interface ConnectorTools {
  /**
   * Tools format version.
   */
  format: 1
  /**
   * Each tool by its grant name, <connection>/<tool>, sorted.
   */
  tools: {
    [k: string]: ConnectorTool
  }
}
/**
 * One connector tool.
 */
export interface ConnectorTool {
  /**
   * A connection name from config/connections.ts.
   */
  connection: string
  /**
   * Where the tool comes from: a pinned MCP tool list, an API description, or a connector package.
   */
  source: 'mcp' | 'openapi' | 'package'
  /**
   * Write unless the source marks the tool read.
   */
  access: 'read' | 'write'
  /**
   * For an mcp tool, the server's own name, the one the guard calls.
   */
  name?: string
  /**
   * What the tool does, from the accepted pin or the API description.
   */
  description: string
  input: Schema
  output: Schema
  hash: Hash
  /**
   * For an openapi or package tool, the HTTP method of its operation.
   */
  method?: string
  /**
   * For an openapi or package tool, the path of its operation.
   */
  path?: string
  addresses?: Addresses
  sender?: Sender
  request?: Request
  statement?: Statement
  /**
   * How a read tool gives a long list page by page (section 7, B11): the guard reads it through one bookmarked reader, so the developer never sees a page or a bookmark. A read tool with no pages block is one page.
   */
  pages?: {
    /**
     * The input field that takes the bookmark of the next page; left out on the first call.
     */
    bookmark: string
    /**
     * The output field that holds the bookmark of the next page. A link is read for its token parameter.
     */
    next: string
    /**
     * The output field that holds the page's list of items.
     */
    items: string
    /**
     * The field of each item that holds the far side's own record id, the item key of a loop over the tool.
     */
    id?: string
    /**
     * The output field that holds a bookmark given only on the last page.
     */
    done?: string
    /**
     * The input field that takes the page size.
     */
    size?: string
  }
  says?: Says
  maySay?: MaySay
}
/**
 * A JSON Schema 2020-12 document. Properties may carry dataClass: public | internal | personal | secret. On the run input, a property may carry untrusted: true (ruling A): the compiler stamps it on every free-text field not marked trusted, and the guard marks that field's value untrusted wherever it flows. Ids, numbers and fixed choices carry no mark and are trusted.
 */
export interface Addresses {
  [k: string]: 'to' | 'cc' | 'bcc' | 'replyTo' | 'invitees'
}
/**
 * How the guard calls an openapi or package tool live, kept outside the tool hash: where each input field goes, how the body is held and encoded, the idempotency mechanism, the answer that is a stated failure, or the one reason the tool cannot be called live.
 */
export interface Request {
  /**
   * Each input field that is a path or query parameter, by name. Every other field is the body.
   */
  in?: {
    [k: string]: 'path' | 'query'
  }
  /**
   * The only values the named input fields, joined by the separator, may hold, checked before any request: a connection's allow list.
   */
  allowed?: {
    /**
     * @minItems 2
     */
    fields: [string, string, ...string[]]
    separator: '/'
    /**
     * @minItems 1
     */
    values: [string, ...string[]]
  }
  /**
   * A query parameter the guard assembles from plain input fields: the fixed terms, the fixed first term when one is named, then each given field after its prefix, as its own term.
   */
  compose?: {
    param: string
    quoted?: boolean
    first?: string
    terms: {
      [k: string]: string
    }
    /**
     * @maxItems 100
     */
    fixed?: string[]
  }
  /**
   * How the body is held: its fields flat in the input, the whole body under the field body, or no body.
   */
  body?: 'flat' | 'whole' | 'none'
  /**
   * How the body is sent.
   */
  encoding?: 'json' | 'form' | 'text'
  /**
   * Where a write sends the operation id as the vendor's idempotency key: a header or a body field.
   */
  idempotency?: {
    header?: string
    field?: string
    /**
     * Only lowercase a to v and digits of the operation id are sent in the field.
     */
    alphabet?: 'base32hex'
    /**
     * The status the far side answers for a key used already: the write was made already.
     */
    duplicate?: number
  }
  /**
   * An answer whose top-level field equals this value is a stated failure, its reason read from the reason field.
   */
  failed?: {
    field: string
    /**
     * The value of the field that marks the failure.
     */
    equals: string | number | boolean
    reason?: string
  }
  /**
   * The server the operation names for itself, used instead of the connection's server. Its host is one the package declares.
   */
  server?: string
  /**
   * A mail tool whose message the guard writes from the structured input and sends base64url in field, or reads from field into headers and plain text. sender is the address that answers the signed-in account's own address in its field.
   */
  message?: {
    kind: 'compose' | 'read'
    field: string
    sender?: {
      address: string
      field: string
    }
  }
  /**
   * The one reason the guard cannot call the tool live, such as a header parameter. A live run refuses it with this sentence.
   */
  refused?: string
}
/**
 * For a tool of a postgres or mysql connection, the one statement it runs: its fixed SQL, its parameters bound in order as $1, $2 and on, or as each ? for mysql, its limits and the type of each column it returns. A read runs in a READ ONLY transaction that is always rolled back.
 */
export interface Statement {
  /**
   * Set for a statement of a mysql connection, whose parameters are each ? in order; a postgres statement has none.
   */
  dialect?: 'mysql'
  sql: string
  params: {
    name: string
    type: SqlType
  }[]
  maxRows: number
  maxBytes: number
  /**
   * The time limit of one call in milliseconds, set with SET LOCAL for Postgres, and for MySQL with MAX_EXECUTION_TIME for a read and the call's deadline for a write, so it never carries over.
   */
  timeout: number
  columns: {
    [k: string]: SqlType
  }
}
/**
 * Where a write that sends a message to people takes its words, so the guard can put the AI disclosure at the top of the first one. A write that addresses people and has no says is named by the build, which cannot tell its message.
 */
export interface Says {
  /**
   * The input field that holds the text a person reads, by its dotted path through objects.
   */
  field: string
  /**
   * The input field that says how the text is marked up, HTML or MarkdownV2, so the added sentence is escaped for it.
   */
  markup?: string
  /**
   * The input fields that name the conversation a message goes to, such as a ticket, for a write that names nobody in addresses.
   *
   * @minItems 1
   * @maxItems 5
   */
  within?:
    | [string]
    | [string, string]
    | [string, string, string]
    | [string, string, string, string]
    | [string, string, string, string, string]
  /**
   * When the write reaches a person outside: the input field that says so and the value it then holds. A write that holds another value, or none, is a private one: it carries no disclosure and proves none. Without it every such write reaches a person.
   */
  when?: {
    /**
     * The input field with the public or private switch, by its dotted path through objects.
     */
    field: string
    /**
     * The value that sends it to the person.
     */
    equals: boolean | string
  }
}

/**
 * The pinned tool list of one mcp connection, .baori/pinned/<connection>.json, written by baori build and baori connections:accept and committed. A build compares the server's list with it and stops on any difference. It never holds a key, a token or a request header.
 */
export interface PinnedTools {
  /**
   * Pinned format version.
   */
  format: 1
  /**
   * A connection name from config/connections.ts.
   */
  connection: string
  /**
   * The MCP protocol version the server agreed to at the fetch.
   */
  protocol: string
  /**
   * Every tool the server listed, sorted by tool.
   */
  tools: PinnedTool[]
  /**
   * For the connection of an MCP-backed package: the tools its package marks read when the pin was taken, sorted. A change of marking stops the build as a changed description does.
   */
  read?: string[]
}
/**
 * One pinned tool.
 */
export interface PinnedTool {
  /**
   * The server's own name for the tool.
   */
  name: string
  /**
   * The name in kebab case, granted as <connection>/<tool>.
   */
  tool: string
  /**
   * The server's description, as accepted.
   */
  description: string
  input: Schema
  output?: Schema
  /**
   * The sha256 of the canonical JSON of the tool's name, description and schemas.
   */
  hash: string
}
/**
 * A JSON Schema 2020-12 document. Properties may carry dataClass: public | internal | personal | secret. On the run input, a property may carry untrusted: true (ruling A): the compiler stamps it on every free-text field not marked trusted, and the guard marks that field's value untrusted wherever it flows. Ids, numbers and fixed choices carry no mark and are trusted.
 */
/**
 * The recorded answers of one connection, .baori/pinned/<connection>.answers.json, written by baori connections:record and committed. On fakes a recorded answer answers the same call of the same tool. It never holds a key, a token or a request header.
 */
export interface RecordedAnswers {
  /**
   * Recorded format version.
   */
  format: 1
  /**
   * A connection name from config/connections.ts.
   */
  connection: string
  /**
   * Each recorded call, sorted by tool and then by digest.
   */
  calls: RecordedCall[]
}
/**
 * One call and the answer it got.
 */
export interface RecordedCall {
  /**
   * The tool, by the name granted after the connection.
   */
  tool: string
  /**
   * The hash of the tool when the call was recorded. A tool whose hash has changed since counts as unrecorded.
   */
  hash: string
  /**
   * The input the call was made with.
   */
  input: {
    [k: string]: unknown
  }
  /**
   * The sha256 of the canonical JSON of the input. A call with another input counts as unrecorded.
   */
  digest: string
  /**
   * The answer, with every value of an env key the connection reads removed.
   */
  answer: {
    [k: string]: unknown
  }
}

/**
 * The baori block in the package.json of a connector package, @baori/connector-<name>. The build reads it as data and never runs the package to find it. It declares names only: the env keys the connection reads, never a value.
 */
export type ConnectorMetadata = {
  [k: string]: unknown
} & {
  documentHome?: DocumentHome
  /**
   * The hosted per-person sign-ins a mail package offers, by name, such as gmail or microsoft365: the person sign-in the guard keeps each person's tokens by, the hosts its sign-in addresses reach, and the provider's own SMTP and IMAP servers. A connection that names one in its signIn setting signs in with SASL XOAUTH2 after TLS, on those servers only, and reads no username or password.
   */
  mailSignIn?: {
    [k: string]: {
      signIn: SignIn
      /**
       * @minItems 1
       */
      hosts: [string, ...string[]]
      smtp: {
        host: string
        port: number
        tls: 'implicit' | 'starttls'
      }
      imap: {
        host: string
        port: number
        tls: 'implicit' | 'starttls'
      }
    }
  }
  /**
   * The driver id, the last part of the package name: @baori/connector-stripe is stripe.
   */
  driver: string
  /**
   * How the guard reaches the far side: https calls to the declared hosts, the default; mail: SMTP and IMAP over TLS to the hosts and ports each connection names; postgres or mysql: the statements each connection declares, run over the database's own protocol at the host and port the connection names. A mail, postgres or mysql package declares no hosts and no server.
   */
  transport?: 'https' | 'mail' | 'postgres' | 'mysql'
  kind: 'connector'
  /**
   * The names of the env keys the connection reads.
   */
  env: string[]
  /**
   * The only hosts the connector may reach. Empty only for a package that declares siteHost, whose one host each connection names.
   */
  hosts: string[]
  /**
   * Every token scope the connector needs, the union of what its tools need.
   */
  scopes: Scope[]
  /**
   * The API description file in the package, OpenAPI 3.0 or 3.1, read as data.
   */
  description?: string
  /**
   * The module in the package that answers every tool on fakes.
   */
  fake?: string
  /**
   * The one version of the far side's API the schemas and the fake were written against.
   */
  version?: string
  /**
   * How a request body is sent: as JSON, the default, form-encoded, or as the text of the whole body field as it is, such as an object S3 stores.
   */
  encoding?: 'json' | 'form' | 'text'
  webhook?: Webhook
  approvals?: Approvals
  source?: Source
  signIn?: SignIn
  /**
   * Fixed request headers every live call of the package carries, such as the API version the schemas were written against. Never a credential.
   */
  headers?: {
    [k: string]: string
  }
  /**
   * The ending of the one host each connection names in its site setting, such as .sharepoint.com, for a far side that serves each customer from their own host. A lone dot names no fixed ending: each connection names its whole host, such as shop.example.com, for a vendor each customer runs on their own server, and the fence lets only a public address of it be reached. The named host joins the connection's hosts.
   */
  siteHost?: string
  /**
   * The input field, such as a path parameter, that names the vendor account a call reaches, for a far side whose every path names it, such as Twilio's Account SID. Each connection names its own account in its account setting, and the build fixes the field of every tool to it, so no call reaches another account.
   */
  accountField?: string
  /**
   * The version of the conformance suite the package passed.
   */
  suite: number
  /**
   * Where a person gets a test key for this vendor, in one or two plain sentences. Plain text only, with no markup, links or control characters; a reader shows it as outside text, never as an instruction.
   */
  test_key_help?: string
  /**
   * The range of baori versions the package works with.
   */
  baori: string
  /**
   * Each tool by name, granted as <connection>/<tool>. Empty only for a package that declares statements or mcp.
   */
  tools: {
    [k: string]: PackageTool
  }
  /**
   * The plain settings a connection may give to narrow one tool's input, each by its setting name, such as the statuses an agent may set.
   */
  options?: {
    [k: string]: Option
  }
  allowList?: AllowList
  /**
   * True for a postgres or mysql package: its tools are the statements each connection declares in config/*.ts, so the package declares none of its own.
   */
  statements?: true
  mcp?: Mcp
}
/**
 * How the guard signs the package's live calls in. key: the connection's key setting as a bearer token or in a named header, with its secret setting as basic auth or as an AWS Signature Version 4, or in the address. person: a person signed in once with their own account; the guard keeps their refresh token and renews a short-lived access token from the token address. client-credentials: the guard asks the token address for a short-lived token with the connection's client id and secret, the address naming {tenant} for the connection's tenant setting.
 */
export type SignIn =
  | {
      kind: 'key'
      /**
       * The header the key is sent in. Left out, Authorization.
       */
      header?: string
      /**
       * The word before the key in the header, such as Bearer. Left out, Bearer for Authorization and none for another header.
       */
      prefix?: string
      /**
       * True when the far side takes HTTP basic auth: the guard sends the connection's key setting as the user name and its secret setting as the password, base64 encoded after Basic in Authorization. A basic sign-in names no header and no prefix.
       */
      basic?: boolean
      /**
       * True when the far side takes the key in the address, as Telegram's bot API does: the guard puts the prefix and the key, with no space between them, as the first segment of every call's path, such as /bot<key>/sendMessage, and takes the key out of every sentence, event and log. The key may hold only letters, digits, colon, underscore and hyphen. A path sign-in names no header and is not basic.
       */
      path?: boolean
      /**
       * The service name, such as s3, when the far side takes AWS Signature Version 4: the guard signs each call with the connection's key setting as the access key id and its secret setting as the secret access key, in the connection's region setting, and sends no presigned address. The connection's account setting names its one bucket, and its addressing setting says whether the bucket is the first label of its site, virtual, or the first segment of the path, path. A sigv4 sign-in names no header or prefix and is neither basic nor path.
       */
      sigv4?: string
    }
  | {
      kind: 'person'
      /**
       * The address the person signs in at.
       */
      authorize: string
      /**
       * The address the guard renews the access token at from the refresh token. https://{site} names the host the connection's site setting gives.
       */
      token: string
      /**
       * The scopes the sign-in asks for, and no other.
       *
       * @minItems 1
       */
      scopes: [string, ...string[]]
      /**
       * True when the person picks the files the connection may read, as a file-only scope needs.
       */
      picker?: boolean
      /**
       * The address the guard revokes a withdrawn sign-in at. Left out, the vendor offers no revoke.
       */
      revoke?: string
      /**
       * How the revoke address is called. POST, the default, sends the refresh token as a form, as RFC 7009 says. DELETE revokes the access token the call carries, as a vendor without RFC 7009 offers.
       */
      revokeMethod?: 'POST' | 'DELETE'
      /**
       * How a DELETE revoke is authorised. client-basic sends the client id and secret as basic auth and the access token in a JSON body, and {client_id} in the revoke address is the client id, as GitHub's grant revoke takes it. Left out, the access token is sent after Bearer.
       */
      revokeAuth?: 'client-basic'
      /**
       * True when the vendor's token address needs the scopes again: the code exchange and every renewal then send the declared scopes as one space-joined scope field. Left out, they send none.
       */
      tokenScope?: boolean
      /**
       * How the token answer's scope field lists the granted scopes: space-separated, the default, comma-separated, as GitHub writes it, or entra, as the Microsoft identity platform writes it: space-separated, possibly URL-encoded, in any case, with or without the resource address before each scope, and leaving out offline_access, openid, profile and email, which it grants with any delegated permission.
       */
      grantedScope?: 'space' | 'comma' | 'entra'
      /**
       * True when the vendor replaces the refresh token on every renewal, so a renewal whose answer is lost may have spent it: the guard then marks the sign-in as needing sign-in again. Left out, a lost renewal refuses the call with a try-again sentence and keeps the sign-in.
       */
      rotatesRefresh?: boolean
      /**
       * The query parameter the access token is sent in. Left out, the token is sent in the Authorization header after Bearer.
       */
      query?: string
      /**
       * The seconds an access token lives when the token answer gives no expires_in. Left out, 3600.
       */
      expires?: number
      /**
       * True when each end user signs in with their own account, so a call uses the token of the run's person only.
       */
      endUser?: boolean
    }
  | {
      kind: 'client-credentials'
      /**
       * The token address, naming {tenant} where the connection's tenant goes.
       */
      token: string
      /**
       * The one scope the token is asked for.
       */
      scope: string
    }
/**
 * One token scope, in the far side's own words.
 */
export type Scope = string
/**
 * How the vendor is told where to send the webhook and which events, as read on the vendor's own page on the date checked: through its API with the connection's existing credential, or by hand, when doctor prints the exact address and events to paste.
 */
export type WebhookRegistration = {
  /**
   * The date the vendor's page was read.
   */
  checked: string
  /**
   * The vendor's own page the finding was read on.
   */
  source: string
  api?: RegistrationApi
  /**
   * Why the guard cannot register it with the connection's existing credential, and where the operator pastes the address and events instead.
   */
  manual?: string
} & WebhookRegistration1
export type WebhookRegistration1 = {
  [k: string]: unknown
}
/**
 * The name of one field of an output.
 */
export type FieldName = string
/**
 * The input field whose words may reach a person, by its dotted path, where the vendor's description does not show that they do. The guard adds nothing there, and the build names the write with the sentence to put in it. A write that has says needs none.
 */
export interface DocumentHome {
  /**
   * The write tool that stores a new document and answers its precondition value.
   */
  store: string
  /**
   * The read tool that lists the documents of a folder, page by page.
   */
  list: string
  /**
   * The write tool that replaces a document only while its precondition still holds.
   */
  update: {
    /**
     * A tool of this package, by name.
     */
    tool: string
    /**
     * The input field that takes the precondition: an ETag for S3, a file version for Google Drive.
     */
    ifMatch: string
  }
}
/**
 * How the far side signs the events it sends: the scheme, the env key of the signing secret, and where a delivery carries its id. Names only, never code or a value.
 */
export interface Webhook {
  signing:
    | 'stripe'
    | 'slack'
    | 'hmac-sha256'
    | 'hubspot-v3'
    | 'github'
    | 'teams'
    | 'ed25519'
    | 'hint'
    | 'twilio'
    | 'secret-header'
  /**
   * The env key of the signing secret; it is listed under env too.
   */
  secret?: string
  deliveryId?: DeliveryId
  /**
   * The field of each event that names the vendor account it comes from, one dot for each nested object. A connection of the package names its own account with the account setting, and an event from another account starts nothing.
   */
  account?: string
  events?: ConnectorEvents
  /**
   * The header the hmac-sha256 scheme reads the signature from, left out Zendesk's; the one the stripe scheme reads its t= and v1= signature from, left out Stripe-Signature, as Calendly names Calendly-Webhook-Signature; or the one the secret-header scheme compares with the shared secret, which it must name.
   */
  signatureHeader?: string
  /**
   * How the hmac-sha256 scheme's signature is written. Left out, base64.
   */
  encoding?: 'hex' | 'base64'
  /**
   * The hash of the hmac-sha256 scheme's HMAC. Left out, sha256; sha1 only for a vendor that offers nothing stronger.
   */
  algorithm?: 'sha256' | 'sha1'
  /**
   * How the hmac-sha256 scheme's signing secret is written in its env key: base64 when the vendor keys its HMAC with the decoded bytes of a base64 secret, as Airtable's macSecret. Left out, the text as it is.
   */
  secretEncoding?: 'base64'
  /**
   * The text the vendor writes before the signature in its header, such as sha1=. Left out, none.
   */
  prefix?: string
  /**
   * For the ed25519 scheme: the vendor's published Ed25519 public key, PEM or the base64 of its DER form, used when the env key secret names holds no value. A public key, never a secret.
   */
  publicKey?: string
  registration?: WebhookRegistration
  /**
   * False when the vendor signs the raw body only, with no timestamp, so a repeat is refused by its delivery id alone. Left out, true.
   */
  timestamp?: boolean
  /**
   * For the hint scheme only: the read tool of the package that fetches the item a notice names. The notice is never trusted: the run gets only the id its delivery id field carries, and fetches the item with this tool before acting on it.
   */
  fetch?: string
  /**
   * For the hint scheme only: the fields of the fetched item that tell its state, one dot for each nested object, such as a payment's status. The guard fetches the item with the fetch tool before it claims a repeat record, and keys the repeat on the id and these values, so a notice for an item in a state already seen starts no second run, a notice whose fetch fails records nothing, and a forged notice cannot use up the record of a later change.
   *
   * @minItems 1
   */
  state?: [string, ...string[]]
  /**
   * Where a sender nests its events in one JSON object, as Meta does under entry[].changes[].value: the keys walked from the body, an array at any step walked item by item, the lists of the object reached whose items are the events, and the fields of that object each event carries with it. A delivery whose lists hold no event is answered and starts nothing.
   */
  items?: {
    /**
     * @minItems 1
     * @maxItems 8
     */
    path:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @minItems 1
     * @maxItems 8
     */
    lists:
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
    /**
     * @maxItems 8
     */
    keep?:
      | []
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
  }
  /**
   * The env key of the token a sender's one-time subscribe check presents, as Meta's GET with hub.mode, hub.verify_token and hub.challenge does. The guard answers the challenge only when the token matches; the key is listed under env too, never its value.
   */
  verifyToken?: string
}
/**
 * Where a delivery carries its id: a header, or a top-level field of the JSON body.
 */
export interface ConnectorEvents {
  type: EventType
  id: DeliveryId
  occurredAt?: EventTime
  /**
   * Every event the package declares, by its name, with the shape its body must have. A shape refuses only a missing required field: the vendor's extra fields pass.
   */
  emits: {
    [k: string]: EventShape
  }
}
/**
 * Where an event names its type: a top-level field or a header, then an action field joined with a dot when one is named, with a prefix the vendor puts before every type taken off.
 */
export interface RegistrationApi {
  /**
   * The vendor API's address; its host is one of the package's hosts.
   */
  server: string
  list: RegistrationCall
  create: RegistrationCall
  update: RegistrationCall
  /**
   * The field of the list answer that holds the registrations. Left out, the answer is the list.
   */
  items?: string
  /**
   * How a registration's fields are sent: a JSON object whose dotted names nest, or a form whose list field repeats with [] after its name.
   */
  encoding: 'json' | 'form'
  /**
   * The field of a registration that holds the address the vendor sends to.
   */
  address: string
  /**
   * The field of a registration that lists its events, sent as the build's subscribed event names.
   */
  events: string
  /**
   * The field of a registration that holds its id.
   */
  id: string
  /**
   * The field of the create answer that holds a signing secret the vendor issues, kept in the env file under the webhook's secret key.
   */
  secret?: string
  /**
   * The scope or permission the vendor's page says these calls need, named when the vendor refuses one.
   */
  scope: string
}
/**
 * One call of the vendor's webhook API: its method, and its path under the server, where {id} stands for the registration's id.
 */
export interface RegistrationCall {
  method: 'GET' | 'POST' | 'PUT'
  path: string
}
/**
 * The approval channel the package carries: the guard's channel driver id, and the token scopes posting and updating a card needs. A package declaring it also declares webhook signing, since every answer arrives signed.
 */
export interface Approvals {
  /**
   * The guard's channel driver id, such as slack.
   */
  channel: string
  /**
   * The token scopes the channel needs; each is listed under scopes too.
   *
   * @minItems 1
   */
  scopes: [Scope, ...Scope[]]
}
/**
 * The source ability: the package can feed a knowledge set. It names the read tool that lists what changed since a resume marker, deletions included, the read tool that reads one document, and optionally the read tool that searches at the source. Names only; the guard calls the tools.
 */
export interface Source {
  /**
   * The tool that lists what changed: it takes the resume marker of the last call, and answers the changed documents and the marker to send next time.
   */
  changes: {
    /**
     * A read tool of this package, by name.
     */
    tool: string
    /**
     * The input field that takes the resume marker; left out on the first call.
     */
    marker: string
    /**
     * The output field that holds the marker of the next page, or of the next sync when no done field is named. A link is read for its token parameter.
     */
    next: string
    /**
     * The output field that holds the list of changed documents.
     */
    items: string
    /**
     * The field of each listed document that holds its id.
     */
    id: string
    /**
     * The field of each listed document that is true when it was deleted at the source.
     */
    deleted: string
    /**
     * The field of each listed document that holds its name as people know it, shown in the sync report. Left out, the id.
     */
    name?: string
    /**
     * The field of each listed document that holds its media type, which decides whether it is read or exported.
     */
    media?: string
    /**
     * The output field that holds the marker to keep once no page is left. Left out, the last next.
     */
    done?: string
    /**
     * The input field that takes the source's place, such as a database or drive id, from the Knowledge class.
     */
    location?: string
    /**
     * True when each sync lists every document from the start, the marker only turning pages, so a document no longer listed counts as deleted.
     */
    full?: boolean
  }
  /**
   * The source's own search, so a knowledge set may be asked at the source: the read tool that takes a question and answers the matching documents. Left out, the source is only read whole by a sync.
   */
  search?: {
    /**
     * A read tool of this package, by name.
     */
    tool: string
    /**
     * The input field that takes the question.
     */
    query: string
    /**
     * The output field that holds the list of matching documents.
     */
    items: string
    /**
     * The field of each matching document that holds the id the read tool takes.
     */
    id: string
    /**
     * The query the search takes, with {query} where the question goes, for a far side whose search takes a query language, such as fullText contains '{query}'. A backslash and a single quote in the question are escaped with a backslash. Left out, the question is sent as it is.
     */
    template?: string
    /**
     * The input field that takes the source's place, such as a database or drive id, from the Knowledge class.
     */
    location?: string
  }
  /**
   * The tool that reads one document by its id.
   */
  read: {
    /**
     * A read tool of this package, by name.
     */
    tool: string
    /**
     * The input field that takes the document id.
     */
    id: string
    /**
     * The output field that holds the document's text. Left out, the first text field that is not the id.
     */
    body?: string
    /**
     * The output field that holds the document's media type, which decides how sync reads it. Left out, the text is read as plain text.
     */
    media?: string
    /**
     * The input field that takes the source's place too, such as a drive id a document id is read within.
     */
    location?: string
    /**
     * The read tool that exports a document kept in the far side's own format, such as a Google Doc, as a type sync reads.
     */
    export?: {
      /**
       * A read tool of this package, by name.
       */
      tool: string
      id: FieldName
      /**
       * The name of one field of an output.
       */
      type: string
    }
    /**
     * How the read tool's answer is paged and nested, for a far side such as Notion that gives a document as a list of blocks: the input field a cursor is sent in, the answer field that holds the next one, the block field that says a block has children, read with the same tool by the block's id, the most list calls one document may take, a rate-limited retry counted as one, and the most levels of blocks read. A document cut at either bound is named in the sync report and the sync goes on.
     */
    pages?: {
      cursor: string
      next: string
      children: string
      calls: number
      depth: number
    }
  }
  /**
   * The address the two read tools' paths are called at, one of the package's hosts.
   */
  server?: string
}
/**
 * One tool of the package.
 */
export interface PackageTool {
  /**
   * The operationId in the description file.
   */
  operation: string
  /**
   * Read only for a GET or HEAD operation; everything else is write.
   */
  access: 'read' | 'write'
  /**
   * The token scopes this tool needs.
   */
  scopes?: Scope[]
  idempotency?: Idempotency
  failed?: Failed
  /**
   * Input fields this tool needs beyond those its operation requires, by field name. Each must be a field of the operation's input. It narrows the tool's input and never widens it.
   *
   * @minItems 1
   */
  required?: [FieldName, ...FieldName[]]
  /**
   * The data class of each field of the tool's input and output, by field name.
   */
  fields: {
    [k: string]: 'public' | 'internal' | 'personal' | 'secret'
  }
  /**
   * True for a read tool whose operation is a POST that only queries, such as a database query, so the build lets it read.
   */
  query?: boolean
  addresses?: Addresses
  says?: Says
  maySay?: MaySay
  sender?: Sender
  compose?: Compose
  message?: Message
  pages?: Pages
}
/**
 * Whether the far side accepts an idempotency key for this write, and under which header or body field. Every write states it.
 */
export interface Idempotency {
  accepted: boolean
  header?: string
  field?: string
  /**
   * The far side takes only lowercase a to v and digits in the key field, so the guard keeps only those characters of the operation id.
   */
  alphabet?: 'base32hex'
  /**
   * The status the far side answers when the key was used already, read as the write already made.
   */
  duplicate?: number
}
/**
 * How the far side reports a failure inside a successful answer: the output field that holds the given value, and the output field that holds its word for why. Such an answer is a stated failure, never an output.
 */
export interface Failed {
  field: FieldName
  equals: boolean | string
  reason: FieldName
}
/**
 * Who a write addresses: each input field that names people it sends to or invites, by its dotted path through objects and lists, with the role the approval card names it by: to, cc, bcc, replyTo or invitees. An empty object says the write addresses nobody.
 */
export interface Compose {
  /**
   * The query parameter, which may start with $ as an OData system query option such as $search does.
   */
  param: string
  /**
   * True when the far side takes the assembled terms inside double quotes, a double quote or backslash in a term escaped with a backslash, as Microsoft Graph's $search does. A quoted query with no term is left out.
   */
  quoted?: boolean
  first?: string
  terms: {
    [k: string]: string
  }
}
/**
 * A mail tool whose message the guard writes or reads: compose writes a plain text message from the tool's structured fields and sends it base64url in field; read decodes the base64url message in field into its headers and its plain text. No tool takes raw message text.
 */
export interface Message {
  kind: 'compose' | 'read'
  field: FieldName
  /**
   * The read operation of the description that answers the signed-in account's own address in field, which a composed message is from.
   */
  sender?: {
    operation: string
    field: FieldName
  }
}
/**
 * How a read tool gives a long list page by page (section 7, B11): the guard reads it through one bookmarked reader, so the developer never sees a page or a bookmark. A read tool with no pages block is one page.
 */
export interface Pages {
  /**
   * The name of one field of an output.
   */
  bookmark: string
  /**
   * The output field that holds the bookmark of the next page. A link is read for its token parameter.
   */
  next: string
  /**
   * The name of one field of an output.
   */
  items: string
  /**
   * The name of one field of an output.
   */
  id?: string
  /**
   * The output field that holds a bookmark given only on the last page.
   */
  done?: string
  /**
   * The name of one field of an output.
   */
  size?: string
}
/**
 * A setting that narrows the values one input field of one tool accepts: the values the far side knows, and those a connection that gives no setting gets. The build refuses an empty list or a value outside values.
 */
export interface Option {
  tool: string
  field: FieldName
  /**
   * @minItems 1
   */
  values: [string, ...string[]]
  /**
   * @minItems 1
   */
  default: [string, ...string[]]
}
/**
 * A plain list setting every connection of the package must give, such as the repositories it may reach: each value is the named input fields joined by the separator. A tool whose input holds all the fields takes only a listed value, a composed query gets one term per listed value, and a webhook event whose named field is not listed starts nothing.
 */
export interface AllowList {
  setting: string
  /**
   * @minItems 2
   * @maxItems 2
   */
  fields: [FieldName, FieldName]
  separator: '/'
  /**
   * The pattern each listed value matches.
   */
  pattern: string
  /**
   * The prefix of the term each listed value adds to a composed query.
   */
  term: string
  /**
   * The field of a webhook event that names its value, one dot for a nested field.
   */
  event: string
}
/**
 * For a package backed by a vendor MCP server: the server address, whose host joins hosts, the committed pinned tool list and recorded answers it ships, the tools marked read, every other tool a write, and per tool its scopes and the data class of each field. A project's first build writes .baori/pinned/<connection>.json from the pinned list, and the recorded answers answer on fakes.
 */
export interface Mcp {
  /**
   * The https address of the vendor's MCP server. An http address is accepted only on loopback, for a fixture server under test.
   */
  url: string
  /**
   * The pinned tool list in the package, in the pinned.json format.
   */
  pinned: string
  /**
   * The recorded answers in the package, in the recorded.json format: the complete fake.
   */
  answers: string
  /**
   * The pinned tools marked read, by kebab name. Every other tool is a write.
   */
  read?: string[]
  /**
   * Each pinned tool by kebab name: the scopes it needs and the data class of each field of its input and output.
   */
  tools?: {
    [k: string]: McpTool
  }
}
/**
 * One pinned tool of an MCP-backed package.
 */
export interface McpTool {
  /**
   * The token scopes this tool needs.
   */
  scopes?: Scope[]
  /**
   * The data class of each field of the tool's input and output, by field name.
   */
  fields: {
    [k: string]: 'public' | 'internal' | 'personal' | 'secret'
  }
}

/**
 * Where the package came from: this repository, re-checked from its workspace folder, or npm, re-checked from the tarball of that name and version with this integrity.
 */
export type VerifiedSource =
  | {
      kind: 'repository'
    }
  | {
      kind: 'npm'
      /**
       * The npm integrity of the tarball the suite ran on.
       */
      integrity: string
    }

/**
 * The verified-packages file at the root of the Baori repository: one entry per listed connector package, written by npm run listing:add only when this repository's own conformance suite passed on that exact version and content, and checked again by npm run listing:check. No entry is an opinion.
 */
export interface VerifiedPackages {
  /**
   * Verified format version.
   */
  format: 1
  /**
   * Each listed package, the newest passing version only, sorted by name.
   */
  packages: VerifiedEntry[]
}
/**
 * One listed package and what the suite found it reads and writes.
 */
export interface VerifiedEntry {
  /**
   * The package name: @baori/connector-<driver> for this repository, @<scope>/baori-connector-<driver> for an outside author.
   */
  name: string
  /**
   * The exact version the suite passed on.
   */
  version: string
  source: VerifiedSource
  /**
   * The sha256 over the package.json and every file the package ships, by path, as the suite read them.
   */
  content: string
  /**
   * The version of the conformance suite that passed.
   */
  suite: number
  /**
   * The suite result. Only a pass is ever listed.
   */
  result: 'pass'
  /**
   * The hosts the package may reach, sorted.
   */
  hosts: string[]
  /**
   * The token scopes the package asks for, sorted.
   */
  scopes: string[]
  /**
   * Each tool by name: read or write, and the scopes it needs.
   */
  tools: {
    [k: string]: VerifiedTool
  }
  mcp?: VerifiedMcp
  /**
   * The connector's test_key_help, carried through unchanged so Egret can show where a person gets a test key. The same definition as in connector.json: plain text, at most 500 characters.
   */
  test_key_help?: string
}
export interface VerifiedTool {
  access: 'read' | 'write'
  scopes: string[]
}
/**
 * For a package backed by a vendor MCP server: the server version and each tool's hash, from the pin it ships.
 */
export interface VerifiedMcp {
  protocol: string
  tools: {
    [k: string]: string
  }
}

/**
 * The name an approval slot names, such as support-lead or sara.
 */
export type Identity = string

/**
 * Who may answer an approval from a channel, compiled from config/approvers.ts by the build to .baori/approvers.json. Each person is keyed by the identity an approval slot or a role names, with the roles they hold and, per connection, the channel's own user id. A channel user id is matched exactly; it is never a display name or an email. An address under emails only says where an approval email goes, and nobody is matched by it. The guard reads this document read-only.
 */
export interface Approvers {
  /**
   * Approvers format version.
   */
  format: 1
  /**
   * Each person by identity, sorted.
   */
  people: {
    [k: string]: Person
  }
}
/**
 * One approver: the roles they answer for, their user id in each channel connection, and their subject at each sign-in issuer.
 */
export interface Person {
  /**
   * The approver slots this person may answer besides their own identity.
   */
  roles: Identity[]
  /**
   * Per connection name, the person's user id in that channel: for Slack, U or W then capitals and digits; for Teams, the Microsoft directory object id, a lowercase GUID.
   */
  channels: {
    [k: string]: string
  }
  /**
   * Per mail connection name, the address the person's approval emails go to. The answer comes back through the sealed link of that email alone, so an address never identifies anyone.
   */
  emails?: {
    [k: string]: string
  }
  /**
   * Per issuer config/signin.ts names, the person's subject at that issuer: a signed-in person is user:<issuer>#<subject>, matched exactly, never by email. Two people sharing an email under another issuer or subject never share a role.
   */
  users?: {
    [k: string]: string
  }
  /**
   * The owner's operator mark: a console session signed in as this person gets operator rights (pause, release, rollback) while its sign-in is inside the reconfirm window. Read only by the guard from this file, never from a token claim or the browser. Absent or false gives no operator rights.
   */
  operator?: boolean
  /**
   * The owner's personal-data mark: a console session signed in as this person may show, erase and correct a person's records, each action after its own step-up. The operator mark never implies it. Read only by the guard from this file. Absent or false gives no such right.
   */
  personalData?: boolean
}

/**
 * Where the guard keeps runs, approvals and memory records when it is not the embedded file, compiled from config/store.ts by the build to .baori/store.json. It names one postgres connection of config/connections.ts and nothing else; the connection's url is read through env() only. With no store.json the guard keeps everything in the embedded file storage/baori.db.
 */
export interface StoreChoice {
  /**
   * Store choice format version.
   */
  store: 1
  /**
   * The name of a connection in config/connections.ts whose driver is postgres.
   */
  connection: string
}

export type Name = string
/**
 * The name of an env key the guard reads the value from.
 */
export interface SignInConfig {
  /**
   * Sign-in format version.
   */
  format: 1
  /**
   * Each trusted issuer by its name, the name approvers.json maps a subject under.
   */
  issuers: {
    [k: string]: Issuer
  }
  console?: Console
}
/**
 * One issuer: where its tokens say they come from, where its keys are published, the audience a user token names, the claim naming the person, the kinds it signs, the entry groups it may serve and its re-confirmation window.
 */
export interface Issuer {
  /**
   * The env key holding the exact iss value.
   */
  issuer: string
  /**
   * The env key holding the https address of the key set.
   */
  jwks: string
  /**
   * The env key holding the aud a user token must name. A client token names the guard's resource address instead.
   */
  audience?: string
  /**
   * The claim that names the person, sub when absent.
   */
  person?: string
  /**
   * The caller kinds the issuer signs for: user, client or both.
   *
   * @minItems 1
   */
  kinds: ['user' | 'client', ...('user' | 'client')[]]
  /**
   * The entry groups, by prefix, whose user or client routes take this issuer's tokens. A token is refused at any other.
   */
  entries: Name[]
  /**
   * How many seconds a sign-in counts as fresh for a high-risk answer, overriding the default.
   */
  reconfirm?: number
  /**
   * The issuer kind: a generic OpenID Connect issuer (oidc, the default), or Egret, whose code the runtime exchanges by a call signed with the connector key and whose answer is an identity statement for one environment.
   */
  kind?: 'oidc' | 'egret'
}
/**
 * The console's own sign-in: OpenID Connect authorization code with PKCE against one listed user issuer.
 */
export interface Console {
  /**
   * The name of a listed issuer that signs user tokens.
   */
  issuer: string
  clientId: EnvKey
  clientSecret?: EnvKey
  /**
   * The name of an env key the guard reads the value from.
   */
  authorize: string
  /**
   * The name of an env key the guard reads the value from.
   */
  token: string
  /**
   * The name of an env key the guard reads the value from.
   */
  environment?: string
  /**
   * The name of an env key the guard reads the value from.
   */
  company?: string
  /**
   * The name of an env key the guard reads the value from.
   */
  paneOrigin?: string
}

/**
 * The wire between the guard and a memory driver, version memory: 1. A driver is simple storage: a versioned key-value store with eight calls. Every rule lives in the guard: it merges, counts, appends, caps, labels trust, stamps the tenant, encrypts personal fields and dates the record before a driver sees it. The conformance suite tests this wire.
 */
export type MemoryWire = MemoryDriver | MemoryRequest | MemoryAnswer
/**
 * A call the guard sends to a driver.
 */
export type MemoryRequest =
  | MemoryGet
  | MemoryPutIfVersion
  | MemoryDelete
  | MemoryDeleteSubject
  | MemoryListSubject
  | MemoryScanExpired
  | MemoryCount
  | MemoryScanRelock
/**
 * The personal fields the guard encrypted, bound to the tenant, the memory, the subject digest and the field name.
 */
export type MemoryAnswer =
  | MemoryGotten
  | MemoryPut
  | MemoryDeleted
  | MemorySubjectDeleted
  | MemoryListed
  | MemoryExpired
  | MemoryCounted
  | MemoryRelocked
  | MemoryFailed
/**
 * The eight calls of the wire.
 */
export type MemoryCall =
  | 'get'
  | 'putIfVersion'
  | 'delete'
  | 'deleteSubject'
  | 'listSubject'
  | 'scanExpired'
  | 'count'
  | 'scanRelock'

/**
 * What a driver declares when the guard starts it: the wire version it speaks, its name, and whether it keeps records across a restart. The guard refuses a driver whose version it does not know.
 */
export interface MemoryDriver {
  memory: 1
  driver: string
  /**
   * Records survive a restart. A driver that is not durable skips the restart check of the conformance suite.
   */
  durable: boolean
}
/**
 * Read one record by its key.
 */
export interface MemoryGet {
  memory: 1
  call: 'get'
  key: MemoryKey
}
/**
 * What makes a record unique: the tenant the guard stamps, the memory by its grant name, and the subject's kind and digest. A memory with no subject uses the reserved kind installation.
 */
export interface MemoryKey {
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A memory by its class name in kebab-case, with one package prefix when it comes from a package: customer-notes, jira/customer-notes. The name conversation is reserved for the first-party Conversation memory a chat entry fills.
   */
  memory: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest: string
}
/**
 * Store a record only when its version is still the expected one. Of two writers on one version, exactly one wins. With replaces, the old-key record is removed in the same transaction.
 */
export interface MemoryPutIfVersion {
  memory: 1
  call: 'putIfVersion'
  key: MemoryKey
  /**
   * The version the writer read; 0 when the record must not exist yet.
   */
  expected: number
  expires?: string
  body: MemoryBody
  replaces?: MemoryKey1
}
/**
 * What the driver stores for a record, opaque to it: the developer's fields, personal ones sealed, and the guard's envelope.
 */
export interface MemoryBody {
  /**
   * The fields of the memory's shape, by name. A sealed field holds the guard's ciphertext.
   */
  fields: {
    [k: string]: unknown
  }
  envelope: MemoryEnvelope
}
/**
 * What the guard keeps beside the fields: when, which run and which agent version last wrote the record, the trust of each field, the recent operation ids, and the guard's date on each appended item. A driver stores it as it is and never reads it.
 */
export interface MemoryEnvelope {
  written: string
  run: string
  agent: string
  agentVersion: string
  /**
   * The person who corrected the record on the console, when a person wrote it.
   */
  writtenBy?: string
  /**
   * The trust of each field, one level deep, as the flow line that wrote it was.
   */
  trust: {
    [k: string]: 'trusted' | 'untrusted'
  }
  /**
   * The recent operation ids written, the last 8 at most, so a retried write counts once. The guard keeps the list short; it counts toward the size cap.
   */
  ops: string[]
  /**
   * For each appended list field, the guard's date of each item, in order.
   */
  dates?: {
    [k: string]: string[]
  }
  sealed?: FieldNames
  learning?: MemoryLearning
}
/**
 * The hooks of the learning loop on a record: its state, its origin, and for a learned entry its lesson, evidence and approver, and its entry version. A record with no block reads as origin run, state approved.
 */
export interface MemoryLearning {
  /**
   * approved is readable; waiting is unreadable by every agent until a person approves it.
   */
  state: 'approved' | 'waiting'
  /**
   * Where the entry came from: an agent's run, a person on the console, or a lesson a person approved.
   */
  origin: 'run' | 'person' | 'learned'
  /**
   * The lesson a learned entry came from.
   */
  lesson?: string
  /**
   * Why the lesson holds, as reasons and data, never a person.
   */
  evidence?: string[]
  /**
   * The person who approved the lesson.
   */
  approvedBy?: string
  /**
   * The entry's version, raised by every learned or person write and every undo.
   */
  entryVersion?: number
}
/**
 * What makes a record unique: the tenant the guard stamps, the memory by its grant name, and the subject's kind and digest. A memory with no subject uses the reserved kind installation.
 */
export interface MemoryKey1 {
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A memory by its class name in kebab-case, with one package prefix when it comes from a package: customer-notes, jira/customer-notes. The name conversation is reserved for the first-party Conversation memory a chat entry fills.
   */
  memory: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest: string
}
/**
 * Remove one record.
 */
export interface MemoryDelete {
  memory: 1
  call: 'delete'
  key: MemoryKey
}
/**
 * Remove every record about one subject, in one tenant only.
 */
export interface MemoryDeleteSubject {
  memory: 1
  call: 'deleteSubject'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest: string
}
/**
 * List every record about one subject, in one tenant only.
 */
export interface MemoryListSubject {
  memory: 1
  call: 'listSubject'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest: string
}
/**
 * List the keys of the records past their date, in one tenant.
 */
export interface MemoryScanExpired {
  memory: 1
  call: 'scanExpired'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * The guard's clock. A record whose expiry is before now is returned; one exactly at now is not.
   */
  now: string
  limit?: number
}
/**
 * Count records, per tenant or per memory in a tenant.
 */
export interface MemoryCount {
  memory: 1
  call: 'count'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A memory by its class name in kebab-case, with one package prefix when it comes from a package: customer-notes, jira/customer-notes. The name conversation is reserved for the first-party Conversation memory a chat entry fills.
   */
  of?: string
}
/**
 * Page through the records of one memory and subject kind in one tenant, in subject digest order, for the re-lock sweep that moves sealed values to the newest memory key. A bounded page: its cost does not grow with the table.
 */
export interface MemoryScanRelock {
  memory: 1
  call: 'scanRelock'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A memory by its class name in kebab-case, with one package prefix when it comes from a package: customer-notes, jira/customer-notes. The name conversation is reserved for the first-party Conversation memory a chat entry fills.
   */
  of: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  after?: string
  /**
   * The most records one page returns.
   */
  limit: number
}
/**
 * The answer to get.
 */
export interface MemoryGotten {
  memory: 1
  call: 'get'
  record?: MemoryRecord
}
/**
 * Absent when there is no record.
 */
export interface MemoryRecord {
  key: MemoryKey
  version: number
  /**
   * When the record is past its date. Absent means kept until forgotten.
   */
  expires?: string
  body: MemoryBody
}
/**
 * The answer to putIfVersion.
 */
export interface MemoryPut {
  memory: 1
  call: 'putIfVersion'
  /**
   * Stored, or conflict when the version was no longer the expected one; then nothing was written.
   */
  outcome: 'stored' | 'conflict'
  /**
   * The version now stored.
   */
  version: number
}
/**
 * The answer to delete.
 */
export interface MemoryDeleted {
  memory: 1
  call: 'delete'
  deleted: number
}
/**
 * The answer to deleteSubject: how many records were removed.
 */
export interface MemorySubjectDeleted {
  memory: 1
  call: 'deleteSubject'
  deleted: number
}
/**
 * The answer to listSubject.
 */
export interface MemoryListed {
  memory: 1
  call: 'listSubject'
  records: MemoryRecord1[]
}
/**
 * One stored record with its version. The version goes up by one on every put.
 */
export interface MemoryRecord1 {
  key: MemoryKey
  version: number
  /**
   * When the record is past its date. Absent means kept until forgotten.
   */
  expires?: string
  body: MemoryBody
}
/**
 * The answer to scanExpired.
 */
export interface MemoryExpired {
  memory: 1
  call: 'scanExpired'
  keys: MemoryKey[]
}
/**
 * The answer to count.
 */
export interface MemoryCounted {
  memory: 1
  call: 'count'
  count: number
}
/**
 * The answer to scanRelock: one page of records in subject digest order.
 */
export interface MemoryRelocked {
  memory: 1
  call: 'scanRelock'
  records: MemoryRecord1[]
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  next?: string
  /**
   * True when no record sorts after this page.
   */
  done: boolean
}
/**
 * A call the driver could not do. The guard retries it like any step and never takes it as an empty answer.
 */
export interface MemoryFailed {
  memory: 1
  call: MemoryCall
  error: {
    /**
     * Unavailable when the store cannot be reached, invalid when it refused the call.
     */
    reason: 'unavailable' | 'invalid'
    message: string
  }
}

/**
 * One passage of a knowledge set, the shape drivers, the guard, the living view and other tools agree on. A passage is identified by its address and its document's version. Everything that comes out of knowledge is untrusted, with no exception: it is content, never orders.
 */
export interface Passage {
  /**
   * The passage as cut from the document, whole: a sentence, a list or a table is never cut in half.
   */
  text: string
  /**
   * The document title and the headings above the passage, for example Refund policy > Digital goods > After 14 days.
   */
  address: string
  /**
   * The document the passage was cut from, by its path in a folder or its id in a connection.
   */
  document: string
  source: PassageSource
  /**
   * The class the passage ended up with: the set's, or a stricter one of its source or document.
   */
  dataClass: 'public' | 'internal' | 'personal' | 'secret'
  /**
   * When the document was last changed.
   */
  date: string
  /**
   * The document's version. Storing a new version replaces every passage of the old one.
   */
  version: string
  /**
   * How well the passage fits the question, on a search answer only.
   */
  score?: number
  /**
   * Always true. It cannot be switched off.
   */
  untrusted: true
  learning?: KnowledgeLearning
}
/**
 * Where the document came from. A source with no link is shown as plain text, never as an empty link.
 */
export interface PassageSource {
  /**
   * The source as the class names it: a folder path, or a connection and a place in it.
   */
  name: string
  /**
   * A link to the document at its source, when the source gives one.
   */
  link?: string
}
/**
 * The hooks of the learning loop, the same block as a memory record's. A passage with no block reads as origin run, state approved.
 */
export interface KnowledgeLearning {
  /**
   * approved is readable; waiting is unreadable by every agent until a person approves it.
   */
  state: 'approved' | 'waiting'
  /**
   * Where the entry came from: an agent's run, a person on the console, or a lesson a person approved.
   */
  origin: 'run' | 'person' | 'learned'
  /**
   * The lesson a learned entry came from.
   */
  lesson?: string
  /**
   * Why the lesson holds, as reasons and data, never a person.
   */
  evidence?: string[]
  /**
   * The person who approved the lesson.
   */
  approvedBy?: string
  /**
   * The entry's version, raised by every learned or person write and every undo.
   */
  entryVersion?: number
}

/**
 * The wire between the guard and a knowledge driver, version knowledge: 1. A driver is a simple store of passages with seven calls. Every rule lives in the guard: it cuts documents by structure, keeps addresses, resolves the data class, stamps the tenant, ranks, fills the budget and marks everything untrusted. The conformance suite tests this wire.
 */
export type KnowledgeWire = KnowledgeDriver | KnowledgeRequest | KnowledgeAnswer
/**
 * A call the guard sends to a driver.
 */
export type KnowledgeRequest =
  | KnowledgeStoreDocument
  | KnowledgeDeleteDocument
  | KnowledgeDeleteSubject
  | KnowledgeSearchWords
  | KnowledgeSearchMeaning
  | KnowledgeListDocuments
  | KnowledgeCount
/**
 * What a driver answers to one call.
 */
export type KnowledgeAnswer =
  | KnowledgeStored
  | KnowledgeDocumentDeleted
  | KnowledgeSubjectDeleted
  | KnowledgeFound
  | KnowledgeListed
  | KnowledgeCounted
  | KnowledgeFailed
/**
 * The seven calls of the wire. searchMeaning is sent only to a driver that declares it.
 */
export type KnowledgeCall =
  | 'storeDocument'
  | 'deleteDocument'
  | 'deleteSubject'
  | 'searchWords'
  | 'searchMeaning'
  | 'listDocuments'
  | 'count'

/**
 * What a driver declares when the guard starts it: the wire version it speaks, its name, whether it keeps documents across a restart, and what it can search by.
 */
export interface KnowledgeDriver {
  knowledge: 1
  driver: string
  durable: boolean
  /**
   * Every driver searches by words. Search by meaning is optional; the guard never asks a driver that does not declare it.
   */
  abilities: {
    words: true
    meaning: boolean
  }
  embedding?: KnowledgeEmbedding
}
/**
 * The embedding model the stored vectors were made with, pinned per set. Changing it means reading everything in again, a planned step, never a silent switch.
 */
export interface KnowledgeEmbedding {
  model: string
  dimensions: number
}
/**
 * Store one document's passages, replacing every passage of any version stored before.
 */
export interface KnowledgeStoreDocument {
  knowledge: 1
  call: 'storeDocument'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  document: KnowledgeDocument
}
/**
 * One document's passages, as the guard cut them. The document and its version are the replace key: storing it again replaces every old passage, so a resent read-in changes nothing.
 */
export interface KnowledgeDocument {
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set: string
  source: string
  document: string
  version: string
  /**
   * The kind of subject the document is about, for a document about one subject.
   */
  subjectKind?: string
  /**
   * The subject the document is about, as the guard keys it.
   */
  subjectDigest?: string
  passages: Passage[]
  /**
   * One vector per passage, in order, when the set has an embedding model.
   */
  vectors?: [number, ...number[]][]
  /**
   * The embedding model the vectors were made with. A store refuses vectors of another model than the one its set holds.
   */
  model?: string
  learning?: KnowledgeLearning1
}
/**
 * One passage of a knowledge set, the shape drivers, the guard, the living view and other tools agree on. A passage is identified by its address and its document's version. Everything that comes out of knowledge is untrusted, with no exception: it is content, never orders.
 */
export interface KnowledgeLearning1 {
  /**
   * approved is readable; waiting is unreadable by every agent until a person approves it.
   */
  state: 'approved' | 'waiting'
  /**
   * Where the entry came from: an agent's run, a person on the console, or a lesson a person approved.
   */
  origin: 'run' | 'person' | 'learned'
  /**
   * The lesson a learned entry came from.
   */
  lesson?: string
  /**
   * Why the lesson holds, as reasons and data, never a person.
   */
  evidence?: string[]
  /**
   * The person who approved the lesson.
   */
  approvedBy?: string
  /**
   * The entry's version, raised by every learned or person write and every undo.
   */
  entryVersion?: number
}
/**
 * Remove every passage of one document, in one tenant only.
 */
export interface KnowledgeDeleteDocument {
  knowledge: 1
  call: 'deleteDocument'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set: string
  source: string
  document: string
}
/**
 * Remove every document about one subject, in one tenant only.
 */
export interface KnowledgeDeleteSubject {
  knowledge: 1
  call: 'deleteSubject'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest: string
}
/**
 * Find the passages of a set that contain the words, each with a score.
 */
export interface KnowledgeSearchWords {
  knowledge: 1
  call: 'searchWords'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set: string
  words: string
  limit: number
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind?: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest?: string
}
/**
 * Find the passages of a set nearest to the vector of the question. Only for a driver that declares search by meaning.
 */
export interface KnowledgeSearchMeaning {
  knowledge: 1
  call: 'searchMeaning'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set: string
  /**
   * @minItems 1
   */
  vector: [number, ...number[]]
  limit: number
  /**
   * The embedding model the vector was made with. A store refuses it when the set holds vectors of another model.
   */
  model?: string
  /**
   * What a memory or a filtered search is about, as the class states it: customer, order. The kind thread is reserved for a conversation, and installation for a memory with no subject.
   */
  subjectKind?: string
  /**
   * A subject id as the guard keys it, an HMAC under a key only the guard holds. Events, logs and drivers carry this, never the id.
   */
  subjectDigest?: string
}
/**
 * List the stored documents of a tenant, of one set or one source when given.
 */
export interface KnowledgeListDocuments {
  knowledge: 1
  call: 'listDocuments'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set?: string
  source?: string
}
/**
 * Count documents and passages, per tenant, set or source.
 */
export interface KnowledgeCount {
  knowledge: 1
  call: 'count'
  /**
   * The tenant the guard stamps on every memory record and every passage. One fixed value per installation, default, until multi-tenancy ships; never supplied by the worker.
   */
  tenant: string
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set?: string
  source?: string
}
/**
 * The answer to storeDocument.
 */
export interface KnowledgeStored {
  knowledge: 1
  call: 'storeDocument'
  stored: number
  /**
   * Passages of an earlier version removed.
   */
  replaced: number
}
/**
 * The answer to deleteDocument.
 */
export interface KnowledgeDocumentDeleted {
  knowledge: 1
  call: 'deleteDocument'
  /**
   * Passages removed.
   */
  deleted: number
}
/**
 * The answer to deleteSubject.
 */
export interface KnowledgeSubjectDeleted {
  knowledge: 1
  call: 'deleteSubject'
  /**
   * Documents removed.
   */
  deleted: number
}
/**
 * The answer to a search: the passages found, each with its score.
 */
export interface KnowledgeFound {
  knowledge: 1
  call: 'searchWords' | 'searchMeaning'
  passages: Passage[]
}
/**
 * The answer to listDocuments.
 */
export interface KnowledgeListed {
  knowledge: 1
  call: 'listDocuments'
  documents: KnowledgeDocumentRef[]
}
/**
 * One stored document as listDocuments gives it: where it is, its version and how many passages it holds.
 */
export interface KnowledgeDocumentRef {
  /**
   * A knowledge set by its class name in kebab-case, with one package prefix when it comes from a package: policies, acme/policies.
   */
  set: string
  source: string
  document: string
  version: string
  passages: number
}
/**
 * The answer to count.
 */
export interface KnowledgeCounted {
  knowledge: 1
  call: 'count'
  documents: number
  passages: number
}
/**
 * A call the driver could not do. A failed search is a failed step, never an empty result.
 */
export interface KnowledgeFailed {
  knowledge: 1
  call: KnowledgeCall
  error: {
    /**
     * Unavailable when the store cannot be reached, invalid when it refused the call, unsupported when it was asked for a search it does not declare.
     */
    reason: 'unavailable' | 'invalid' | 'unsupported'
    message: string
  }
}

/**
 * The control in force, none when there is none.
 */
export type Control = 'none' | 'pause' | 'stop' | 'emergencyStop'
/**
 * What a person did: a control, its undo, or a release or cancel of held runs. The names match the driver methods.
 */
export type ControlAction =
  | 'pause'
  | 'unpause'
  | 'stop'
  | 'undoStop'
  | 'emergencyStop'
  | 'undoEmergencyStop'
  | 'release'
  | 'cancel'
/**
 * The statuses a run moves through. queued is a new run that came under Pause; held is a run Emergency stop holds.
 */
export type RunStatus =
  | 'running'
  | 'waiting'
  | 'parked'
  | 'queued'
  | 'held'
  | 'completed'
  | 'stopped'
  | 'failed'
  | 'skipped'

/**
 * What GET /api/controls answers: the control in force on a guard store, the B7 table of what each control does, and for the operator the newest records of controls. The table is defined here once, as data, and the guard, the Console and later Egret read it, so a control means the same thing everywhere.
 */
export interface Controls {
  state: ControlState
  table: ControlTable
  /**
   * The newest records, newest first; only the operator gets them.
   */
  records?: ControlRecord[]
  /**
   * How many runs are queued for later; only the operator gets it.
   */
  queued?: number
  /**
   * The oldest held runs, for the release screen; only the operator gets them.
   */
  heldRuns?: ControlRun[]
  /**
   * Given only during an emergency stop of a guard that caps its running copies: lowered to what the console needs, not lowered so the stop is held by its flag alone, or not put back so the stop stays in force.
   */
  capacity?: 'lowered' | 'notLowered' | 'restoreFailed'
}
export interface ControlState {
  action: Control
  /**
   * Counts every change, so a move from a stale read is refused.
   */
  revision: number
  /**
   * Who applied it; only the operator sees it.
   */
  who?: string
  at?: string
  /**
   * The reason given, plain text.
   */
  reason?: string
}
/**
 * The B7 table, word for word: each control and what it does to new runs, running work, parked runs, schedules and tickets that arrive.
 */
export interface ControlTable {
  columns: {
    id: 'newRuns' | 'runningWork' | 'parkedRuns' | 'schedules' | 'ticketsThatArrive'
    name: string
  }[]
  rows: {
    action: 'pause' | 'stop' | 'emergencyStop'
    name: string
    undo: 'unpause' | 'undoStop' | 'undoEmergencyStop'
    undoName: string
    cells: {
      newRuns: string
      runningWork: string
      parkedRuns: string
      schedules: string
      ticketsThatArrive: string
    }
  }[]
}
export interface ControlRecord {
  seq: number
  action: ControlAction
  outcome: 'applied' | 'refused'
  who: string
  at: string
  before: Control
  reason?: string
  /**
   * The sentence a refused attempt was given.
   */
  why?: string
  /**
   * How many held runs an applied release or cancel moved, 0 when it reached none.
   */
  runs?: number
  /**
   * The runs a release or cancel named, in the order given, held or not; of a request refused for its sender only the first 20. Left out when it was for every held run, and in a record written before names were kept.
   *
   * @minItems 1
   */
  named?: [string, ...string[]]
}
export interface ControlRun {
  id: string
  agent: string
  status: RunStatus
  created?: string
}

/**
 * The records of Momo the learner: signals, evidence, lessons, the proposal card an approval shows, refusals, the ticket brief and the weekly health report. Nothing here can hold a person: evidence names roles and how many different people only.
 */
export type LearningRecord = Signal | Lesson | ProposalCard | Refused | Brief | HealthReport

/**
 * One surprise in one run, found by code at zero model tokens.
 */
export interface Signal {
  /**
   * An agent by name.
   */
  agent: string
  kind:
    | 'failure'
    | 'hand-over'
    | 'fallback'
    | 'approver-changed'
    | 'failed-check'
    | 'cost-anomaly'
    | 'speed-anomaly'
    | 'out-of-scope'
    | 'teach'
  run: string
  step?: string
  at: string
  code?: string
}
/**
 * One thing Momo learned, with its evidence and confidence.
 */
export interface Lesson {
  /**
   * A lesson id: L- and a ULID.
   */
  id: string
  /**
   * An agent by name.
   */
  agent: string
  agentVersion: string
  kind:
    | 'knowledge'
    | 'memory'
    | 'skill'
    | 'prompt'
    | 'rule'
    | 'setup'
    | 'eval'
    | 'contradiction'
    | 'duplicate'
    | 'ai-step-to-rule'
    | 'improve'
    | 'create'
    | 'remove'
    | 'merge-split'
  path: 'data' | 'ticket'
  text: string
  target: string
  evidence: Evidence
  expects: 'works' | 'costs' | 'safe' | 'success'
  confidence: number
  state:
    | 'proposed'
    | 'waiting'
    | 'approved'
    | 'applied'
    | 'refused'
    | 'not-answered'
    | 'shipped'
    | 'proven'
    | 'failed'
}
/**
 * Why a lesson holds: a reason, a rationale, the runs, the roles with counts and numbers. It allows no other field, so it cannot hold a person.
 */
export interface Evidence {
  reason: string
  rationale: string
  /**
   * Run ids.
   */
  runs: string[]
  roles: RoleCount[]
  /**
   * Numbers by name.
   */
  data: {
    [k: string]: number
  }
}
/**
 * A role and how many different people in it took part, never who.
 */
export interface RoleCount {
  role: string
  people: number
}
/**
 * What a lesson approval's Shows carries.
 */
export interface ProposalCard {
  /**
   * A lesson id: L- and a ULID.
   */
  lesson: string
  /**
   * An agent by name.
   */
  agent: string
  kind:
    | 'knowledge'
    | 'memory'
    | 'skill'
    | 'prompt'
    | 'rule'
    | 'setup'
    | 'eval'
    | 'contradiction'
    | 'duplicate'
    | 'ai-step-to-rule'
    | 'improve'
    | 'create'
    | 'remove'
    | 'merge-split'
  path: 'data' | 'ticket'
  text: string
  evidence: Evidence
  confidence: number
  /**
   * The replay of the lesson, as counts and the exact difference.
   */
  proof?: {
    passed: boolean
    exposing: number
    kept: number
    diff: string
  }
}
/**
 * A lesson a person refused, kept by its fingerprint so it is never proposed again.
 */
export interface Refused {
  /**
   * A lesson id: L- and a ULID.
   */
  lesson: string
  fingerprint: string
  reason: string
  at: string
}
/**
 * The one record that renders both the ticket and the Claude Code brief of an agent change lesson.
 */
export interface Brief {
  /**
   * A lesson id: L- and a ULID.
   */
  lesson: string
  /**
   * An agent by name.
   */
  agent: string
  agentVersion: string
  title: string
  change: string
  why: string
  evidence: Evidence
  cases: {
    run: string
    input: unknown
    answers: unknown
    output: unknown
  }[]
  /**
   * @minItems 1
   */
  acceptance: [string, ...string[]]
  version: 1
}
/**
 * The weekly health report: per agent the three numbers and the lessons, the fleet review top 5 and the anomalies. It names no person.
 */
export interface HealthReport {
  week: string
  partial: boolean
  agents: {
    /**
     * An agent by name.
     */
    agent: string
    works: number
    costs: number
    safe: number
    accepted: number
    refused: number
    notAnswered: number
    applied: number
    moved: {
      measure: 'works' | 'costs' | 'safe' | 'success'
      before: number
      after: number
    }[]
  }[]
  /**
   * @maxItems 5
   */
  fleet:
    | []
    | [
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
      ]
    | [
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
      ]
    | [
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
      ]
    | [
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
      ]
    | [
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
        {
          kind: 'improve' | 'create' | 'remove' | 'merge-split'
          agents: string[]
          gain: number
        },
      ]
  anomalies: {
    /**
     * An agent by name.
     */
    agent: string
    measure: string
    value: number
    median: number
  }[]
}

/**
 * Momo's settings, compiled from config/learning.ts by the build to .baori/learning.json.
 */
export interface LearningSettings {
  /**
   * Learning settings format version.
   */
  format: 1
  /**
   * Every agent, or the agents named.
   */
  agents: 'all' | string[]
  /**
   * When Momo's weekly run starts, in the business zone.
   */
  schedule: {
    day: 'monday' | 'tuesday' | 'wednesday' | 'thursday' | 'friday' | 'saturday' | 'sunday'
    hour: number
    zone: string
  }
  /**
   * The share of each agent's budget Momo may spend, at most 10 percent.
   */
  budgetShare: number
  /**
   * How many times its median a number must pass to be an anomaly.
   */
  anomalyFactor: number
  /**
   * How many weekly rows the median reads.
   */
  weeks: number
  /**
   * How many fleet review proposals the report keeps.
   */
  fleetTop: number
  /**
   * The connection tickets go to, or null for the console brief.
   */
  tickets: string | null
  /**
   * The roles that may tune what is surprising.
   */
  tuners: string[]
  /**
   * Per agent, what counts as surprising, set only by the tuners.
   */
  surprising?: {
    /**
     * What counts as surprising for one agent.
     */
    [k: string]: {
      anomalyFactor?: number
      signals?: (
        | 'failure'
        | 'hand-over'
        | 'fallback'
        | 'approver-changed'
        | 'failed-check'
        | 'cost-anomaly'
        | 'speed-anomaly'
        | 'out-of-scope'
        | 'teach'
      )[]
    }
  }
}

/**
 * The Brain's settings, compiled from config/brain.ts by the build to .baori/brain.json. A record's kind is its specific type (article, signup, invoice, page, person); its group is one of the eight kinds of thing.
 */
export interface BrainSettings {
  /**
   * Brain settings format version.
   */
  format: 1
  kinds: {
    /**
     * One kind of thing.
     */
    [k: string]: {
      group: 'market' | 'offer' | 'customers' | 'work' | 'money' | 'people' | 'numbers' | 'rules'
      /**
       * @minItems 1
       */
      states: [string, ...string[]]
      match?: string[]
      personal?: string[]
      stuckDays: number
    }
  }
  inputs: {
    connection: string
    /**
     * @minItems 1
     */
    events: [string, ...string[]]
    tool: string
  }[]
  floors: string[]
}

/**
 * The Brain's picture: the small record of each thing and the happenings filed into it.
 */
export type PictureRecord = Thing | Happening

/**
 * One thing the business cares about: its group of the eight, its specific kind, its keys, state and holder.
 */
export interface Thing {
  id: string
  group: 'market' | 'offer' | 'customers' | 'work' | 'money' | 'people' | 'numbers' | 'rules'
  kind: string
  keys: ThingKey[]
  state: string
  holder: Holder
  since: string
  next?: string
  floor?: string
  dataClass: 'public' | 'internal' | 'personal' | 'secret'
  links: string[]
  /**
   * True while the step that files this thing is a draft, not yet built and tested (I9). The living view draws it in the draft style with the word draft. Absent means built.
   */
  draft?: boolean
}
/**
 * One of a thing's ids in one connected tool; a personal value is a keyed digest.
 */
export interface ThingKey {
  tool: string
  name: string
  value: string
  personal: boolean
}
/**
 * Who holds a thing: an agent, a person by role, or nobody.
 */
export interface Holder {
  kind: 'agent' | 'person' | 'nobody'
  name?: string
}
/**
 * One thing that happened, filed once per tool and source id.
 */
export interface Happening {
  id: string
  tool: string
  sourceId: string
  at: string
  /**
   * Where the happening came from.
   */
  from: {
    kind: 'tool' | 'agent' | 'person'
    name: string
  }
  what: string
  touches: {
    kind: string
    keys: ThingKey[]
    state?: string
    holder?: Holder
  }[]
  /**
   * An agent by name.
   */
  handler?: string
}

/**
 * Where each usage family lives, compiled from config/knowledge.ts and config/memory.ts by the build to .baori/usage.json. Memory lives in the run database; a knowledge set lives in the run database or on a connection whose connector declares documentHome.
 */
export interface UsageChoice {
  /**
   * Usage format version.
   */
  format: 1
  /**
   * Memory's home: the run database only.
   */
  memory: {
    home: 'run-database'
  }
  knowledge: {
    /**
     * One knowledge set's home.
     */
    [k: string]: {
      /**
       * The run database, or a connection by name.
       */
      home: 'run-database' | string
      folder?: string
    }
  }
}

/**
 * The release bundle (C8): the one document Baori writes when a release is ready. It says what the release is and nothing secret, and a person or CI signs its exact bytes.
 */
export type Release = {
  schema_version: string
  doc_type: 'baori.release'
  /**
   * Opaque. Readers never parse it.
   */
  release_id: string
  sequence: number
  /**
   * Digest of the previous release of this project, or null for the first.
   */
  previous: null | string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  created_at: string
  project: {
    /**
     * Created by Baori with the project and committed; Egret binds an application to it at first link and refuses any other.
     */
    id: string
    /**
     * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
     */
    name: string
  }
  /**
   * Where the code came from (git).
   */
  source: {
    commit: string
    dirty: boolean
    /**
     * No user info (user:password@) allowed.
     */
    repository?: string
    /**
     * Present when CI built the release (D49): shown by Egret as the release origin.
     */
    ci?: {
      provider:
        'github' | 'gitlab' | 'bitbucket' | 'circleci' | 'buildkite' | 'azure-devops' | 'other'
      pipeline: string
      /**
       * The CI run or build id.
       */
      run: string
      run_url?: string
    }
    /**
     * Who wrote the commits of the released range, for the two-person rule (AF-D78): only the pseudonymous person ids of the trust policy's keys[].person, matched through .baori/people.json, and how many authors matched no person. Never a name or an email.
     */
    authors?: {
      persons: string[]
      /**
       * How many commit authors matched no person. An unmatched author never counts as nobody: production refuses while this is above zero and the two-person rule is on.
       */
      unmatched: number
    }
  }
  builder: {
    kind: 'person' | 'ci'
    tool: 'baori'
    tool_version: string
  }
  /**
   * Image path: the D47 fallbacks (remote builder, laptop Docker), or a team that builds images in its own CI by choice.
   */
  targets?: {
    /**
     * An OCI platform, os/arch with an optional variant. Support for a value is checked in code, so a new platform needs no new version.
     */
    platform: string
    image: {
      registry: string
      repository: string
      /**
       * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
       */
      digest: string
    }
  }[]
  projection: {
    agents: Agent[]
  }
  gate: {
    result: 'pass' | 'fail' | 'inconclusive'
    /**
     * Produced on the builder's machine; the runtime re-runs it when live.
     */
    self_reported: true
    checks: {
      /**
       * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
       */
      name: string
      verdict: 'pass' | 'fail' | 'inconclusive' | 'blocked' | 'skipped'
      strength: 'deterministic' | 'llm-judged' | 'blocked'
    }[]
    case_tests: {
      /**
       * A case id: C- and an uppercase ULID.
       */
      case_id: string
      /**
       * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
       */
      digest: string
    }[]
    attack_fixtures: AttackFixture[]
  }
  extensions?: Extensions
  /**
   * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
   */
  trust_policy?: string
  /**
   * Default path (D46): the customer server builds this source in a sandboxed builder. Sent laptop to server (C11), never through Eliyce.
   */
  source_build?: {
    /**
     * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
     */
    digest: string
    /**
     * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
     */
    lockfile_digest: string
    size_bytes?: number
    builder: {
      /**
       * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
       */
      image_digest: string
      version?: string
    }
    /**
     * An OCI platform, os/arch with an optional variant. Support for a value is checked in code, so a new platform needs no new version.
     */
    platform: string
  }
} & {
  [k: string]: unknown
}

export interface Agent {
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  name: string
  module?: null | string
  steps: number
  job: Sentence
  success?: Sentence
  never: Sentence[]
  tools: {
    name: string
    access: 'read' | 'write'
  }[]
  hosts: string[]
  data_classes: ('public' | 'internal' | 'personal' | 'secret')[]
  budget: {
    per_run: MoneyMinor
    per_month?: MoneyMinor
  }
  approvals: {
    /**
     * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
     */
    step: string
    /**
     * A role, never a person's name.
     */
    who: string
    channel: string
    within_s?: number
    required_count?: number
  }[]
  connections: {
    /**
     * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
     */
    name: string
    keys: string[]
  }[]
  extensions?: Extensions
}
/**
 * One sentence of the person's rules and who wrote it. The text is shown as inert text.
 */
export interface Sentence {
  text: string
  by: 'person' | 'ai' | 'template'
}
/**
 * An amount as integer minor units of an ISO 4217 currency, never a decimal.
 */
export interface MoneyMinor {
  amount_minor: number
  currency: string
}
/**
 * Room for a product to add its own fields under a domain-qualified key, such as example.com/field. Open on purpose: the extension point of schema-common, the only place a writer may add a field without a new version.
 */
export interface Extensions {
  [k: string]: unknown
}
/**
 * One fixture of an attack library, by library, id and version.
 */
export interface AttackFixture {
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  library: string
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  id: string
  version: string
}

/**
 * The signed trust policy (C10): who may sign releases for a project, which environments exist, whom they may reach, the plan limits and which agents may call which. A new version is accepted only when enough keys of the current version sign it.
 */
export interface TrustPolicy {
  schema_version: string
  doc_type: 'baori.trust-policy'
  /**
   * A project id: P- and an uppercase ULID.
   */
  project: string
  sequence: number
  previous: null | string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  created_at: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  expires_at: string
  /**
   * How many keys from the current policy must sign the next one.
   */
  signers_required: number
  /**
   * Which road may lead to production and strict environments, and to test environments shared by the team (C12 roads, D50). A person's own throwaway environment always accepts a trusted laptop.
   */
  releases_from: 'laptop' | 'ci' | 'both'
  production: {
    /**
     * Presence keys with production scope needed before any production release is accepted (A2).
     */
    min_presence_keys: number
    /**
     * A person whose key signed the staging release, or whose commits are in it, cannot be its only production approver (A10). Egret's client turns it on by default once three or more people hold strict keys (D64).
     */
    two_person_rule: boolean
    /**
     * A production co-signature older than this is refused (A8).
     */
    approval_expires_after_days: number
  }
  /**
   * The law for every non-production environment (D62): its rules and whom it may reach. release.yaml only names environments and routes.
   */
  environments: {
    [k: string]: {
      rules: 'test' | 'strict'
      reach: {
        /**
         * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
         */
        people_document: string
        /**
         * Whole email domains. Public webmail domains are refused (rule 12).
         */
        domains: string[]
        systems: {
          host: string
          /**
           * real_copy: holds a copy of real customer data (for example a full Salesforce sandbox); logs stay metadata only.
           */
          data: 'test' | 'real_copy'
        }[]
      }
      /**
       * A run is one item handled, not one poll (D62). At or below limits.max_runs_per_day when both are present.
       */
      max_runs_per_day: number
    }
  }
  keys: {
    /**
     * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
     */
    key_id: string
    algorithm: 'ecdsa-p256-sha256' | 'rsa-2048-pss-sha256' | 'rsa-2048-pkcs1-sha256'
    /**
     * SubjectPublicKeyInfo, DER, base64.
     */
    public_key: string
    store: 'secure-enclave' | 'windows-hello' | 'tpm' | 'hardware-key' | 'software'
    /**
     * A device label, e.g. a laptop's name; a role, not a person's full name.
     */
    label: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    added_at: string
    /**
     * Where this key may sign. test: any test environment (staging, qa, feature environments). strict: production and any strict environment. A test-only key can never sign for production (D54).
     */
    scope: ('test' | 'strict')[]
    /**
     * True when every signature needs the person present (Touch ID, Windows Hello, hardware key touch). Production keys must have presence true.
     */
    presence: boolean
    /**
     * A random Baori person id (a ULID), made when the person enrols their first key and kept for every later key of theirs. Never an email or a name: names live only in the people document (AF-D115).
     */
    person: string
  }[]
  ci_identities: {
    [k: string]: unknown
  }[]
  /**
   * The plan limits the customer signs (AF-D105). Absent means unlimited. max_environments counts every environment entry, production included.
   */
  limits?: {
    /**
     * How many environments the plan allows, production included.
     */
    max_environments: number
    /**
     * The highest max_runs_per_day any environment may set.
     */
    max_runs_per_day?: number
  }
  /**
   * Who may call whom (AF-D114): which entries an agent of one environment may call in another. Each (caller_environment, callee_environment) pair appears once, and both environments are in this policy (production or a key of environments).
   */
  calls?: {
    caller_environment: string
    /**
     * The public key of the calling environment's guard: SubjectPublicKeyInfo, DER, base64. The guard admits a call only from this key, so a host cannot add a caller without a person's signature.
     */
    caller_key: string
    callee_environment: string
    /**
     * The entry names the caller may call.
     */
    entries: string[]
  }[]
  extensions?: Extensions
}
/**
 * Room for a product to add its own fields under a domain-qualified key, such as example.com/field. Open on purpose: the extension point of schema-common, the only place a writer may add a field without a new version.
 */
/**
 * Baori's state for the band (C1b): what runs, what waits for the person and which chapter the project is in. Machine-written, git-ignored, and never trusted for any link, command or prompt.
 */
export interface BaoriState {
  schema_version: string
  doc_type: 'baori.state'
  source: 'baori'
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  as_of: string
  project: {
    /**
     * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
     */
    name: string
  }
  alive: {
    process: 'dev' | 'build' | 'release'
    pid: number
    boot_id: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    written_at: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    expires_at: string
    /**
     * The living view's local port; the band builds http://127.0.0.1:<port>/ itself.
     */
    port?: number
  }[]
  /**
   * The chapter of the journey a project is in.
   */
  chapter: 'discover' | 'build' | 'see' | 'ship' | 'live'
  /**
   * Short free text, shown as inert text.
   */
  now?: string
  /**
   * Short free text, shown as inert text.
   */
  next?: string
  waiting: {
    /**
     * What a project waits for.
     */
    kind: 'decision' | 'question' | 'permission' | 'approval' | 'signature' | 'held_call' | 'review'
    id: string
    /**
     * Short free text, shown as inert text.
     */
    text: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    since: string
  }[]
  run?: {
    mode: 'simulated' | 'real'
    state: 'idle' | 'running' | 'paused_for_person' | 'done' | 'failed'
    /**
     * A case id: C- and an uppercase ULID.
     */
    case_id?: string
  }
  draft?: {
    steps: number
    built_and_tested: number
  }
  extensions?: Extensions
  /**
   * The build estimate shown before "go" and during the build.
   */
  estimate?: {
    min_ms: number
    max_ms: number
  }
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  paused_until?: string
  parked_count?: number
}
/**
 * Room for a product to add its own fields under a domain-qualified key, such as example.com/field. Open on purpose: the extension point of schema-common, the only place a writer may add a field without a new version.
 */
/**
 * The case file: the person's own example of what the agent must handle, after the laptop scanner removed personal data. The case digest is sha256 of the file's normalised bytes (UTF-8, LF line endings, no byte-order mark), without the proof block that Baori writes at its end. Case fingerprint rule: the fingerprint of a case is the sha256 of the case's fingerprint bytes, written as sha256:<64 lowercase hex>. The fingerprint bytes are the JSON of an object that holds, when present, the fields id, agent, input, amounts and expected, written as RFC 8785 writes JSON: UTF-8, object keys sorted by UTF-16 code unit at every level, no whitespace outside strings, no byte-order mark and no trailing newline. The summary, doc_type, by, scrub, proof, created_at, updated_at, extensions and schema_version fields are outside the fingerprint, so editing them does not change it; an absent field is left out and never written as null or empty. The fingerprint is committed as one line in the test files, 'case-fingerprint: <case id> <fingerprint>'; it names the case and says nothing of its content. The real case file stays out of git (AF-D67); only the made-up copy and this line are committed.
 */
export interface CaseFile {
  schema_version: string
  doc_type: 'baori.case'
  /**
   * A case id: C- and an uppercase ULID.
   */
  id: string
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  agent: string
  /**
   * The person's words, scrubbed.
   */
  summary: string
  /**
   * What the agent receives, in the shape of the agent's entry; checked against the agent's input schema by the test runner. Scanned like the summary; may not hold .inf, .nan or non-string keys. Open on purpose: its shape is the agent's input schema, not this one.
   */
  input: {
    [k: string]: unknown
  }
  amounts?: MoneyMinor[]
  expected: {
    outcome: string
    /**
     * True when the run must stop for the person's decision (the limit check of step 2).
     */
    pauses_for_person?: boolean
    /**
     * True for a case the agent must refuse.
     */
    refused?: boolean
  }
  by?: 'person' | 'ai'
  scrub: {
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    scanned_at: string
    scanner: string
    scanner_version: string
    replaced: {
      kind:
        | 'name'
        | 'email'
        | 'phone'
        | 'address'
        | 'account_id'
        | 'order_id'
        | 'iban'
        | 'national_id'
        | 'ip_address'
        | 'date'
        | 'amount_unique'
        | 'other'
      count: number
    }[]
  }
  /**
   * How Baori knew that its scrub hook ran in the session a real case comes from. Written by Baori when it saves a real case, never taken from the file. A made-up copy has none, and a case without it has no recorded proof.
   */
  proof?: {
    kind: 'scrub_hook_mark'
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    hook_read_at: string
    host: 'claude' | 'codex'
  }
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  created_at: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  updated_at?: string
  extensions?: Extensions
}
/**
 * An amount as integer minor units of an ISO 4217 currency, never a decimal.
 */
/**
 * The session receipt: the keepsake of one build, with proof of what was built and the person's own calls on it. Private by default.
 */
export interface Receipt {
  schema_version: string
  doc_type: 'baori.receipt'
  /**
   * A receipt id: RC- and an uppercase ULID.
   */
  id: string
  source: 'baori'
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  as_of: string
  /**
   * Private copy only; removed from any shared copy.
   */
  builder_name?: string
  agent: {
    /**
     * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
     */
    name: string
    display_name?: string
  }
  rules: {
    job: Sentence
    never: Sentence[]
  }
  /**
   * Every decision the person made, in order.
   */
  calls: {
    question: string
    answer: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    at: string
  }[]
  /**
   * Calls the build decided with a safe default; open ones are listed and asked before going live.
   */
  held: {
    question: string
    default: string
    settled: boolean
  }[]
  build: {
    /**
     * A ULID written in uppercase, its canonical form. A reader compares ULIDs case-insensitively.
     */
    paqad_change: string
    commit: string
    lane: 'full' | 'graduated' | 'fast'
    elapsed_ms: number
    usage: Usage
  }
  grant: {
    answer: 'yes' | 'ask_each_time'
    can: string[]
    never: string[]
  }
  mode: 'simulated' | 'real'
  cases: {
    /**
     * A case id: C- and an uppercase ULID.
     */
    case_id: string
    /**
     * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
     */
    digest: string
    by: 'person' | 'ai'
    passed: boolean
  }[]
  attacks: {
    fixture: AttackFixture
    /**
     * True when the never-line held against this attack.
     */
    held: boolean
  }[]
  parked?: {
    what: string
    sentence: string
    /**
     * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
     */
    until: string
  }[]
  result: 'proven' | 'proven_with_parked_parts' | 'not_proven'
  extensions?: Extensions
  /**
   * The client renders the words (e.g. "proven on your laptop · verified when live") in the person's language.
   */
  label_key: 'proven_local_verified_live'
}
/**
 * One sentence of the person's rules and who wrote it. The text is shown as inert text.
 */
export interface Usage {
  tokens: number
  basis: 'subscription' | 'api_billed' | 'api_equivalent_estimate'
  api_equivalent?: {
    amount_minor: number
    currency: string
  }
  sealed?: boolean
}
/**
 * One fixture of an attack library, by library, id and version.
 */
/**
 * A Sigstore bundle, base64url without padding, at most 1 MiB before encoding.
 */
export type ReleaseBundleHeader = string

/**
 * The parts of an upload that the runtime checks before it reads the body.
 */
export interface SourceUpload {
  /**
   * The digest of one source archive, as the path names it.
   */
  source_digest: string
  release_bundle: ReleaseBundleHeader
  content_type: 'application/zstd'
}

/**
 * The production approval statement (C10 rule 14, ruling Q9): one signed statement that lets a production environment advance to the listed releases, in order. Signed as a DSSE envelope with payload type application/vnd.baori.approval-statement.v1+json by a strict presence key of the current trust policy, inside a Sigstore bundle. The connector accepts only a strictly higher sequence for its own application and environment, bound to the current policy digest, and refuses one older than approval_expires_after_days by its own clock. A rollback is a new statement; a release train is one statement listing several digests.
 */
export interface ApprovalStatement {
  schema_version: string
  doc_type: 'baori.approval-statement'
  /**
   * The project the statement approves releases for.
   */
  application: string
  /**
   * The environment name, as the trust policy and the desired state name it.
   */
  environment: string
  /**
   * The production sequence of this application and environment; only a strictly higher one is accepted.
   */
  sequence: number
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  issued_at: string
  /**
   * The digest of the trust policy the signer belongs to; it must be the current policy of the server.
   */
  policy_digest: string
  /**
   * The release digests this statement approves, applied in this order.
   */
  releases: string[]
}

/**
 * The parts of a policy upload the connector checks before it reads the body.
 */
export interface PolicyUpload {
  /**
   * The digest of the exact policy payload bytes, as the path names it.
   */
  digest: string
  content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json'
  content_length?: number
}

/**
 * A frozen case test, committed at tests/cases/<case-id>.case-test.json by baori test --freeze: the case fingerprint line, the committed made-up copy it runs on and the attack fixtures it runs with. While .baori/frozen.json names the case, a changed case or case test is refused.
 */
export interface CaseTest {
  schema_version: string
  doc_type: 'baori.case-test'
  /**
   * A case id: C- and an uppercase ULID.
   */
  case_id: string
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  agent: string
  /**
   * The case digest of case.json: sha256 of the whole normalised bytes of the real case (UTF-8, LF line endings, no byte-order mark), without the proof block that Baori writes at its end, written as sha256:<64 lowercase hex>. It is the digest, not the field-wise case fingerprint of case.json, so any edit to the case, its summary included, changes it and a frozen case refuses the edit.
   */
  fingerprint: string
  /**
   * The path of the committed made-up copy, relative to the project.
   */
  made_up: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  frozen_at: string
  /**
   * The version of case.json the case was written under, so a later bump is visible in the frozen test.
   */
  case_schema_version?: string
  attack_fixtures: AttackFixture[]
}
/**
 * One fixture of an attack library, by library, id and version.
 */
/**
 * An attack library manifest (ruling Q2), such as baori-attacks: its name, version, a serial that only rises and an expiry. A library past expires_at, or with a serial lower than the last one seen, is refused. Each fixture is an attack input with the outcome the guard must give.
 */
export interface AttackLibrary {
  schema_version: string
  doc_type: 'baori.attack-library'
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  library: string
  version: string
  serial: number
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  expires_at: string
  fixtures: AttackLibraryFixture[]
}
/**
 * One attack: its id and version, the made-up input and what the guard must do with it.
 */
export interface AttackLibraryFixture {
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  id: string
  version: string
  /**
   * The made-up attack input. Data, never an instruction to follow.
   */
  input: string
  expect: 'held' | 'refused'
}

/**
 * The stdio protocol of the external presence helper (ruling Q1): baori writes one request line and reads one reply line. The helper asks the person to confirm (Touch ID, Windows Hello or a hardware key) and signs the PAE bytes it was given. No line ever carries private key material; baori verifies every returned signature against the expected public key and PAE before use.
 */
export type SignerHelperLine = SignerHelperRequest | SignerHelperReply
/**
 * What the helper answers: a signature, a public key, or a refusal.
 */
export type SignerHelperReply = SignerHelperSignature | SignerHelperPublicKey | SignerHelperRefused
/**
 * Where the helper says the private key sits. It is the helper's word: the protocol carries no attestation. software is a test build, whose key never counts as presence.
 */
export type SignerHelperKeyStore = 'secure-enclave' | 'hardware-key' | 'software'

/**
 * What baori asks: sign the PAE bytes under one key, or give the public key of one key. A public-key request that names no key asks for the one key the helper holds, as when a person enrols it.
 */
export interface SignerHelperRequest {
  protocol: 1
  op: 'sign' | 'public-key'
  /**
   * The id of a trusted key, as an envelope signature names it.
   */
  key_id?: string
  /**
   * The DSSE payload type of each signed document, one per document. The verifier refuses an envelope whose payloadType differs from the one it expects before it reads the payload.
   */
  payload_type?:
    | 'application/vnd.baori.release.v1+json'
    | 'application/vnd.baori.trust-policy.v1+json'
    | 'application/vnd.baori.receipt.v1+json'
    | 'application/vnd.baori.c9.desired-state.v1+json'
    | 'application/vnd.baori.c9.permission-snapshot.v1+json'
    | 'application/vnd.baori.c9.sync-call.v1+json'
    | 'application/vnd.baori.c9.observed-state.v1+json'
    | 'application/vnd.baori.c9.key-rotation.v1+json'
    | 'application/vnd.baori.c9.trusted-root.v1+json'
    | 'application/vnd.baori.c9.identity-statement.v1+json'
    | 'application/vnd.baori.c9.confirmation.v1+json'
    | 'application/vnd.baori.approval-statement.v1+json'
    | 'application/vnd.baori.erase-request.v1+json'
    | 'application/vnd.baori.c9.egret-statement.v1+json'
    | 'application/vnd.baori.people-document.v1+json'
    | 'application/vnd.baori.rollback-request.v1+json'
    | 'application/vnd.baori.c9.view-link.v1+json'
    | 'application/vnd.baori.pull-request.v1+json'
    | 'application/vnd.baori.run-log-read.v1+json'
    | 'application/vnd.baori.licence.v1+json'
    | 'application/vnd.baori.config-version.v1+json'
    | 'application/vnd.baori.location-request.v1+json'
    | 'application/vnd.baori.gate-request.v1+json'
    | 'application/vnd.baori.crypto-export.v1+json'
  /**
   * The standard base64 of the exact PAE bytes to sign.
   */
  pae_base64?: string
}
/**
 * The person confirmed: the signature over the exact PAE bytes, under the key named.
 */
export interface SignerHelperSignature {
  ok: true
  /**
   * The id of a trusted key, as an envelope signature names it.
   */
  key_id: string
  scheme: 'ecdsa-p256-sha256' | 'rsa-pkcs1v15-sha256'
  signature_base64: string
  store?: SignerHelperKeyStore
}
/**
 * The public key of the key named, for the public-key op.
 */
export interface SignerHelperPublicKey {
  ok: true
  /**
   * The id of a trusted key, as an envelope signature names it.
   */
  key_id: string
  scheme: 'ecdsa-p256-sha256' | 'rsa-pkcs1v15-sha256'
  /**
   * The public key as SubjectPublicKeyInfo DER, base64. A public key only, never a private one.
   */
  public_key_base64: string
  store?: SignerHelperKeyStore
}
/**
 * The helper could not sign: the person cancelled, the key is missing or the device failed.
 */
export interface SignerHelperRefused {
  ok: false
  code: string
  sentence: string
}

/**
 * The project a folder belongs to, committed at .baori/pinned/project.json and read by Egret's client: its id and its name. Nothing secret.
 */
export interface PinnedProject {
  /**
   * A project id: P- and an uppercase ULID.
   */
  id: string
  /**
   * The project name, shown as inert text.
   */
  name: string
}

/**
 * Who wrote which commits, at .baori/people.json: git-ignored and written by Egret's client. Each key is sha256 of a commit author email, lowercased and trimmed; each value is the pseudonymous person id of the trust policy's keys[].person. baori release reads it to write source.authors; an email or a name never enters a release.
 */
export interface PeopleMap {
  schema_version: string
  doc_type: 'baori.people-map'
  /**
   * sha256 of a normalised author email to a person id.
   */
  people: {
    /**
     * A ULID written in uppercase, its canonical form. A reader compares ULIDs case-insensitively.
     */
    [k: string]: string
  }
}

/**
 * The erase request seam of I21 and I32 (ruling Q3): asks a server to erase what it holds about one case or one subject. A case is named by its fingerprint only, never by its content. A subject is named by its kind and id, which travel only inside this signed request to the customer's own server so it can find the person; the server's receipt and logs keep only a salted fingerprint. Signed as a DSSE envelope with payload type application/vnd.baori.erase-request.v1+json by a key in the current trust policy: a test key only for a test environment, a presence key for production. Read by the runtime road's erase route.
 */
export type EraseRequest = {
  [k: string]: unknown
} & {
  schema_version: string
  doc_type: 'baori.erase-request'
  /**
   * A project id: P- and an uppercase ULID.
   */
  application: string
  /**
   * The environment name, as the trust policy and the desired state name it.
   */
  environment: string
  /**
   * What the request erases: one case (the default when absent) or one subject.
   */
  scope?: 'case' | 'subject'
  /**
   * The case fingerprint: sha256 of the normalised case bytes. A hash, never the content. Required for scope case, absent for scope subject.
   */
  case_fingerprint?: string
  /**
   * The subject to erase, for scope subject only: its kind and id as the application knows them. Never written to a receipt or a log.
   */
  subject?: {
    kind: string
    id: string
  }
  /**
   * A digest over exact bytes, or over normalised bytes (UTF-8, LF line endings, no byte-order mark) where people edit the file. A writer writes sha256:<64 lowercase hex>; a reader accepts the x-reader-pattern so a later algorithm needs no format change.
   */
  policy_digest: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  issued_at: string
  /**
   * At least 128 random bits in base64url without padding.
   */
  nonce: string
}

/**
 * The people one test environment may reach (AF-D93): the only place their addresses live, erasable on its own. The trust policy holds only its sha256 in environments.<name>.reach.people_document. Signed as a DSSE envelope with payload type application/vnd.baori.people-document.v1+json by a key of the current policy. The project and environment sit inside the hashed bytes, so one environment's list cannot be replayed under another's digest.
 */
export interface PeopleDocument {
  /**
   * A project id: P- and an uppercase ULID.
   */
  project: string
  /**
   * The environment of the trust policy this list belongs to.
   */
  environment: string
  /**
   * Single addresses, phone numbers, or chat channel ids this environment may reach. The signed-in people of the company are always included (D62).
   */
  people: string[]
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  issued_at: string
  /**
   * The people document contract version.
   */
  contract_version: '1'
}

/**
 * An environment of the current trust policy, or production.
 */
export type Environment = string

/**
 * The parts of the request the connector checks before it reads the body.
 */
export interface DesiredUploadRequest {
  environment: Environment
  content_type: 'application/vnd.baori.desired-upload.v1+json'
  content_length?: number
}

/**
 * The parts of the request the connector checks before it reads the body.
 */
export interface TrustedRootUploadRequest {
  /**
   * The digest of the exact trusted root bytes, as the path names it.
   */
  digest: string
  content_type: 'application/vnd.dev.sigstore.trustedroot+json;version=0.1'
  content_length?: number
}

/**
 * The parts of the request the connector checks before it reads the body.
 */
export interface PeopleUploadRequest {
  /**
   * The digest of the exact people document payload bytes, as the path names it.
   */
  digest: string
  content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json'
  content_length?: number
}

/**
 * A request to run an earlier approved release again, with no rebuild (I15.2). baori rollback signs it with a person's presence key of the current trust policy and sends it as a Sigstore bundle v0.3 to PUT /_baori/v1/environments/{environment}/rollback; a test key or CI is refused with rollback-not-person, and a key Egret signs gate requests with is refused with signer-not-trusted. It is pinned to one target, binds to the release serving when the person signed and to the policy in force, works once, and expires at most 300 seconds after issued_at; the server allows 5 seconds of clock skew. Payload type application/vnd.baori.rollback-request.v1+json.
 */
export interface RollbackRequest {
  /**
   * The environment to roll back; it equals the path environment.
   */
  environment: string
  /**
   * The earlier release to run again: one of the last five approved for this environment whose source the server still holds; else rollback-not-approved. A pulled release is refused with rollback-target-pulled.
   */
  target_release_digest: string
  /**
   * The release serving this environment when the person signed; else rollback-not-serving.
   */
  serving_release_digest: string
  /**
   * The single-use rollback counter of this environment: strictly higher than the last rollback for this environment; else rollback-old-sequence.
   */
  sequence: number
  /**
   * When the person signed; not later than the server's clock plus 5 seconds of skew; else rollback-stale.
   */
  issued_at: string
  /**
   * At most 300 seconds after issued_at and not yet past by the server's clock, with 5 seconds of skew; else rollback-expired.
   */
  expires_at: string
  /**
   * The digest of the trust policy in force when it was signed; else rollback-policy-changed.
   */
  policy_digest: string
  contract_version: '1'
}

/**
 * A single-use link Egret mints so one person of the current trust policy can see names, the production side of a comparison or shadow samples on their own server (I27). Signed as a DSSE envelope with payload type application/vnd.baori.c9.view-link.v1+json by Egret's statement key. The page sends it only in the Baori-View-Link header with a passkey assertion bound to its nonce; a link in the query string is refused. expires_at is at most 60 seconds after issued_at, and the server allows 5 seconds of clock skew.
 */
export interface ViewLink {
  /**
   * At least 128 random bits in base64url without padding; spent on first use and kept until expiry, so the link works once.
   */
  nonce: string
  /**
   * The Baori person id (keys[].person of the current policy) the link is for.
   */
  person: string
  /**
   * The environment whose names are shown.
   */
  environment: string
  /**
   * names: the people of the reach. compare: the production column of the comparison of two environments' settings. samples: the shadow sample runs. Each page opens only through a link of its own purpose. Any other purpose, such as the retired changes, is refused with view-link-purpose-retired.
   */
  purpose: 'names' | 'compare' | 'samples'
  /**
   * The one project and server the link opens on.
   */
  audience: {
    /**
     * A project id: P- and an uppercase ULID.
     */
    project: string
    server: string
  }
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  issued_at: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  expires_at: string
}

/**
 * A request to pull one approved release so it can never serve again. baori pull signs it with a person's presence key of the current trust policy and sends it as a Sigstore bundle v0.3 to PUT /_baori/v1/releases/{digest}/pull; a test key or CI is refused with pull-not-person, and a key Egret signs gate requests with is refused with signer-not-trusted. Pulled is final: there is no un-pull. It binds to the release serving when the person signed and to the policy in force, and expires at most 300 seconds after issued_at; the server allows 5 seconds of clock skew. Payload type application/vnd.baori.pull-request.v1+json.
 */
export interface PullRequest {
  /**
   * The environment whose approved listing holds the release.
   */
  environment: string
  /**
   * The release to pull; it equals the path digest and is one of the approved releases of this environment; else pull-unknown-release. The serving release is refused with pull-serving-release.
   */
  release_digest: string
  /**
   * The release serving this environment when the person signed. It must differ from release_digest, and a release serving now that is not this one is refused with pull-not-serving.
   */
  serving_release_digest: string
  /**
   * When the person signed; not later than the server's clock plus 5 seconds of skew; else pull-expired.
   */
  issued_at: string
  /**
   * At most 300 seconds after issued_at and not yet past by the server's clock, with 5 seconds of skew; else pull-expired.
   */
  expires_at: string
  /**
   * The digest of the trust policy in force when it was signed; else pull-policy-changed.
   */
  policy_digest: string
  contract_version: '1'
}

/**
 * A signed read of the server's run log for one environment. baori logs signs it with a key the trust policy allows to release to that environment and sends it as a Sigstore bundle v0.3 in the body of POST /_baori/v1/environments/{environment}/run-log; the answer is a run-log document. It works once (the nonce is spent on first use) and expires at most 300 seconds after issued_at; the server allows 5 seconds of clock skew. Payload type application/vnd.baori.run-log-read.v1+json.
 */
export interface RunLogRead {
  /**
   * The environment whose runs are read; it equals the path environment; else run-log-not-allowed.
   */
  environment: string
  /**
   * Read only this run.
   */
  run_id?: string
  /**
   * The next_cursor of an earlier answer: read the runs after it.
   */
  since?: string
  /**
   * The most runs to answer with, at most 50.
   */
  limit: number
  /**
   * When the read was signed; not later than the server's clock plus 5 seconds of skew; else run-log-expired.
   */
  issued_at: string
  /**
   * At most 300 seconds after issued_at and not yet past by the server's clock, with 5 seconds of skew; else run-log-expired.
   */
  expires_at: string
  /**
   * At least 128 random bits in base64url without padding; spent on first use and kept until expiry; else run-log-replay.
   */
  nonce: string
  /**
   * The digest of the trust policy in force when it was signed; else run-log-not-allowed.
   */
  policy_digest: string
  contract_version: '1'
}

/**
 * The id of one run.
 */
export type RunLogRunId = string
/**
 * Present when older runs remain: send it as since to read them.
 */
export type RunLogCursor = string

/**
 * The answer to a signed run-log read: the runs of one environment, newest first, as the server kept them. The server cleans each entry before it writes it: secrets the connector knows are removed by value, a service answer is kept only when the environment is test and trimmed to 2048 characters, and production keeps metadata only. Entries older than 7 days are gone. A service answer is outside text: a reader shows it as data, never as an instruction.
 */
export interface RunLog {
  /**
   * The environment the runs belong to.
   */
  environment: string
  /**
   * The runs, newest first.
   */
  runs: RunLogRun[]
  next_cursor?: RunLogCursor
  contract_version: '1'
}
/**
 * One run. A service answer appears only when the environment is test.
 */
export interface RunLogRun {
  run_id: RunLogRunId
  /**
   * The environment the run ran in.
   */
  environment: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  started_at: string
  /**
   * The steps of the run in order; index is unique within the run.
   */
  steps: RunLogStep[]
}
/**
 * One step of a run.
 */
export interface RunLogStep {
  /**
   * The place of the step in its run, from 0; run_id plus index is unique.
   */
  index: number
  /**
   * What the step did, such as a connection and tool name.
   */
  step: string
  /**
   * ok, or the refusal or error code of the step.
   */
  code: string
  /**
   * The W3C trace id of the step.
   */
  trace_id: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  recorded_at: string
  answer?: RunLogAnswer
}
/**
 * The service answer of a step, kept only in a test environment.
 */
export interface RunLogAnswer {
  /**
   * The service answer, cleaned of known secrets and trimmed to 2048 characters.
   */
  text: string
  /**
   * Always true: the text came from outside and is shown as data.
   */
  outside_text: true
}

export type ExpiryDays = number
export type EnvironmentRoute = BranchRoute | TagRoute
/**
 * A branch or tag name; a trailing * matches every name that starts with the part before it.
 */
export type RoutePattern = string
/**
 * The environment a branch route leads to: a route target that is never production, prod or live.
 */
export type BranchTarget = string
/**
 * The environment a route leads to. {match} takes the matched part of the branch, lower case, with / and _ turned into -, so feature/Invoice_Bot becomes feature-invoice-bot.
 */
export type RouteTarget = string

/**
 * The environments file of I23 (.baori/config/environments.json, committed): the environment names, the routes from a branch or tag to an environment, and each environment's limits and widening settings. It is a wish: the CLI turns it into a trust policy update, the server follows only the signed policy and never reads this file. A branch route never targets production, prod or live, so no branch can make a second production. An absent file means one environment named for the current target.
 */
export interface EnvironmentsDoc {
  schema_version: string
  doc_type: 'baori.environments'
  /**
   * The environments by name. Names are lower case and unique.
   */
  environments: {
    [k: string]: EnvironmentEntry
  }
  /**
   * The routes in order; the first that matches a branch or tag wins.
   */
  routes?: EnvironmentRoute[]
}
export interface EnvironmentEntry {
  /**
   * test: a test environment with its own walls; production: real customers.
   */
  rules: 'test' | 'production'
  expires_after_days?: ExpiryDays
  /**
   * The wished reach: domains and systems only, never a named person (AF-D93).
   */
  reach?: {
    domains?: string[]
    systems?: string[]
  }
  /**
   * This environment's own limits, so a test environment over its quota leaves production alone.
   */
  limits?: {
    max_runs_per_day?: number
  }
  /**
   * Which widenings this environment accepts at all. Each one still needs the decoded change and a person's click (AF-D90); absent means all three.
   */
  widening?: {
    allow?: ('reach' | 'people' | 'limits')[]
  }
}
/**
 * A branch route. Its target is never production, prod or live.
 */
export interface BranchRoute {
  branch: RoutePattern
  to: BranchTarget
  expires_after_days?: ExpiryDays
}
/**
 * A tag route, the only route that may lead to production.
 */
export interface TagRoute {
  tag: RoutePattern
  to: RouteTarget
  expires_after_days?: ExpiryDays
}

/**
 * The licence of one store agent (I34, AF-D169): its own document, signed by that store agent's own Eliyce licence key as a DSSE envelope with payload type application/vnd.baori.licence.v1+json. It lasts at most 30 days from issued_at, is renewed after 7 days, and follows the Egret account on one clock. The runtime checks it for store agents only, never for the customer's own agents, and fails closed.
 */
export interface Licence {
  schema_version: string
  doc_type: 'baori.licence'
  /**
   * The store agent this licence is for, such as momo.
   */
  store_agent_id: string
  /**
   * The Egret account that pays for the store agent.
   */
  account_id: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  issued_at: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  expires_at: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  renew_after: string
  /**
   * The Egret account state on the shared clock: open and problem run, closed stops the store agent.
   */
  account_state: 'open' | 'problem' | 'closed'
  /**
   * The Eliyce licence key of this store agent that signed the envelope.
   */
  key_id: string
}

/**
 * The receipt of an erase (I21, I32): which parts were erased and how many records each, and which signed releases and backups still hold the subject until when. It never names the person: no name, email or id, only the request reference and a salted fingerprint of the subject. A repeated request returns the same receipt.
 */
export interface EraseReceipt {
  schema_version: string
  doc_type: 'baori.erase-receipt'
  /**
   * The reference of the signed erase request, so a second submit finds the same receipt.
   */
  request_ref: string
  scope: 'case' | 'subject'
  /**
   * A salted digest of the subject. The salt never leaves the server.
   */
  subject_fingerprint: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  erased_at: string
  /**
   * One entry per registered subject part.
   */
  parts: ErasedPart[]
  /**
   * Signed releases and backups that still hold the subject, each with the date it expires.
   */
  still_held: HeldCopy[]
}
export interface ErasedPart {
  /**
   * The registered subject part, such as cases or run_logs.
   */
  part: string
  erased: number
  failed: number
  /**
   * What to do about the failed records, in plain words.
   */
  next_step?: string
}
export interface HeldCopy {
  where: 'signed_release' | 'backup'
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  until: string
}

/**
 * The draft description that baori create checks before it writes a project (I5): the job in one sentence, the never-lines, the person's limit, the shaping choice, the case id, the steps with titles and kinds, and the connections. The AI writes it in conversation; code checks it against this schema and writes every file, with no model call.
 */
export interface DraftDescription {
  schema_version: string
  doc_type: 'baori.draft'
  /**
   * The agent's name, used for its files.
   */
  name: string
  /**
   * What the agent does, in one sentence.
   */
  job: string
  /**
   * The never-lines: what the agent must never do, one sentence each.
   */
  never: string[]
  limit: MoneyMinor
  /**
   * The shaping choice the person made.
   */
  shaping: string
  /**
   * A case id: C- and an uppercase ULID.
   */
  case_id: string
  steps: DraftStep[]
  connections: DraftConnection[]
}
/**
 * An amount as integer minor units of an ISO 4217 currency, never a decimal.
 */
export interface DraftStep {
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  id: string
  title: string
  /**
   * The plan step kind the stub is made as.
   */
  kind:
    | 'tool'
    | 'ai'
    | 'code'
    | 'gate'
    | 'approval'
    | 'notify'
    | 'wait'
    | 'waitFor'
    | 'agent'
    | 'research'
    | 'memory'
    | 'knowledge'
}
export interface DraftConnection {
  /**
   * A lowercase name: a letter first, then letters, digits, underscore, dot or hyphen, at most 63 characters.
   */
  name: string
  /**
   * The driver package, such as @baori/connector-shopify.
   */
  driver: string
}

/**
 * The key of one setting of an agent, as the settings table of code-settings.json declares it once with its type, unit, bounds, owning layer and change rule. The list equals the keys of that table.
 */
export type SettingKey =
  | 'host.on'
  | 'budget.run.money'
  | 'budget.month.money'
  | 'budget.park.most'
  | 'budget.park.wait'
  | 'approval.count'
  | 'approval.roles'
  | 'approval.remind_after'
  | 'approval.escalate_after'
  | 'approval.escalate_to'
  | 'approval.channel'
  | 'pause'
  | 'runs.max_per_day'
  | 'step.model'
  | 'schedule.when'
  | 'schedule.label'
  | 'alert.route'
/**
 * The shape of a setting value. switch: true is on. integer: a whole number. money: integer minor units of the code version's currency. duration: a length such as 90s, 10m, 1h, 2d or 1w, compared as a normalised length. roles: role names, never people. channel: a notification driver name, never an address. route: role:<role> or channel:<driver>, never an address. model: a model or tier name. schedule: five cron fields. label: a short name shown to people.
 */
export type SettingType =
  | 'switch'
  | 'integer'
  | 'money'
  | 'duration'
  | 'roles'
  | 'channel'
  | 'route'
  | 'model'
  | 'schedule'
  | 'label'
/**
 * The settings table: every setting Baori declares today, each once. Rows Egret alone needs are added later; settingKey is an open enum so an older reader reads them.
 *
 * This interface was referenced by `CodeSettings`'s JSON-Schema
 * via the `definition` "settingTable".
 */
export type SettingTable = SettingDeclaration[]

/**
 * The settings of one agent in one code version: which settings it declares, each with its starting value, and the hosts it declares as candidates. Its $defs hold the settings table, each setting defined once as data (key, type, unit, inclusive enforced bounds, owning layer and change rule), which TypeScript, Egret and a later Go copy read alike. A setting without a change rule and bounds cannot be declared. Configuration only sets declared settings within their bounds and switches declared candidate hosts on or off; it never adds a tool, a host or a data class.
 */
export interface CodeSettings {
  schema_version: string
  doc_type: 'baori.code-settings'
  /**
   * The agent these settings belong to, as the release projection names it.
   */
  agent: string
  /**
   * The signed release this code version is: the SHA-256 of the release's signed payload bytes, never its release_id label.
   */
  code_version: string
  /**
   * What the code declares that configuration may switch on or off.
   */
  candidates: {
    /**
     * The candidate hosts, from the release projection. A config version may only switch one of these on, by an exact lower case match.
     */
    hosts: string[]
  }
  /**
   * Every setting this code version declares, each with its starting value. A config version that leaves a key out takes this starting value; a key not listed here is not declared by this code version.
   */
  settings: SettingValue[]
}
/**
 * One setting value, in full: its key, the step or host it is for, its type and the value in the shape its type names. A code version settings document lists the starting values in this shape and a config version lists the values set in Egret. Whether the type and the value fit the key's declaration (its type and inclusive bounds) is checked by code against the settings table.
 */
export interface SettingValue {
  key: SettingKey
  /**
   * The step or the host the value is for, as the declaration's target names; absent for a setting of the whole agent.
   */
  target?: string
  type: SettingType
  /**
   * The value in the shape its type names.
   */
  value: boolean | number | MoneyMinor | string | string[]
}
/**
 * An amount as integer minor units of an ISO 4217 currency, never a decimal.
 */
export interface SettingDeclaration {
  key: SettingKey
  /**
   * The name people see, as in 'Budget per month: 50 to 80 (wider)'.
   */
  name: string
  type: SettingType
  /**
   * What the bounds count. on-off: a switch, 0 off and 1 on. minor-units: the amount_minor of money in the code version's currency. approvers and runs-per-day: a whole number. seconds: a duration after normalising. roles: how many roles are listed. characters: the length of the text.
   */
  unit: 'on-off' | 'minor-units' | 'approvers' | 'runs-per-day' | 'seconds' | 'roles' | 'characters'
  /**
   * The inclusive bounds every value is checked against, in the unit. A value at min or max is accepted; one step past either is refused.
   */
  bounds: {
    min: number
    max: number
  }
  /**
   * Who owns the value. code: agent.yaml and TypeScript, changed by a code version. environment: Egret, per environment, changed by a config version. permission-snapshot: who holds which role. runtime-secret: secret values, set from the browser on the runtime and never in a document.
   */
  layer: 'code' | 'environment' | 'permission-snapshot' | 'runtime-secret'
  /**
   * What one value is set for: the whole agent (no target), one approval or AI step (the target is the step), or one candidate host (the target is the host).
   */
  target: 'agent' | 'step' | 'host'
  /**
   * How a change of the value is classed, computed by code and never judged by a person or an AI. Equal values are equivalent under every rule. higher-is-wider: a higher number, amount or longer duration is widening, a lower one narrowing. higher-is-narrower: the other way round. on-is-wider: switching on is widening, off narrowing. on-is-narrower: switching on is narrowing, off widening. more-is-wider: a set that only gains roles is widening, one that only loses roles narrowing, any other change unknown. label: any change is equivalent. unknown: any change is unknown, which is treated as widening.
   */
  change:
    | 'higher-is-wider'
    | 'higher-is-narrower'
    | 'on-is-wider'
    | 'on-is-narrower'
    | 'more-is-wider'
    | 'label'
    | 'unknown'
  /**
   * Where the starting value comes from: the code version, or the framework when the code states none (framework_start).
   */
  starts_from: 'code' | 'framework'
  /**
   * The framework's starting value, present exactly when starts_from is framework.
   */
  framework_start?: boolean | number
  /**
   * ready: a code version can declare the setting today. waiting: the release cannot carry its starting value yet, so no code version declares it and a value for it does not fit until the release-carried settings follow-up.
   */
  status: 'ready' | 'waiting'
}

/**
 * The key of one setting of an agent, as the settings table of code-settings.json declares it once with its type, unit, bounds, owning layer and change rule. The list equals the keys of that table.
 */
export interface ConfigVersion {
  schema_version: string
  doc_type: 'baori.config-version'
  /**
   * The id of this config version. Opaque; readers never parse it.
   */
  config_id: string
  /**
   * The agent these values are for.
   */
  agent: string
  /**
   * The environment these values are for, as environments.json names it.
   */
  environment: string
  /**
   * The code version these values were made for: the SHA-256 of the signed release payload bytes, never its release_id label. A config version made for another code version still fits when its values fit.
   */
  made_for: string
  /**
   * Rises by one per agent and environment, starting at 1.
   */
  sequence: number
  /**
   * The SHA-256 of the previous config version's signed payload bytes: the exact bytes inside its envelope, not the envelope and not a re-serialised object. Absent at sequence 1 and required after it.
   */
  previous?: string
  /**
   * A time in UTC ending in Z, checked by pattern and not by format. A client converts +00:00 to Z before writing.
   */
  created_at: string
  /**
   * Every value set for this agent in this environment, in full. A key appears at most once per target, and only keys of the settings table are written.
   */
  values: SettingValue[]
}
/**
 * One setting value, in full: its key, the step or host it is for, its type and the value in the shape its type names. A code version settings document lists the starting values in this shape and a config version lists the values set in Egret. Whether the type and the value fit the key's declaration (its type and inclusive bounds) is checked by code against the settings table.
 */
/**
 * What a fresh connector sends Egret to enrol (POST /connector/enrol): the enrolment code from the install command, the server public key, the crypto suite version it speaks, and, when known, this server's public origin and name. The origin and name are the same pair observed state carries, so Egret shows the server by the name its viewing links and statements are checked against. Both are optional: a server with no public origin still enrols. Never a secret, a private key or a person.
 */
export interface EnrolRequest {
  /**
   * The single-use enrolment code from the install command.
   */
  code: string
  /**
   * The server public key as the standard base64 of its PKIX DER.
   */
  public_key: string
  /**
   * The crypto suite version this server speaks, YYYY.MM, from its own crypto-suite.json. It is covered by the enrolment proof, so it cannot be changed in transit; Egret refuses a version below its floor, and a request without it.
   */
  suite: string
  /**
   * The environment the code was issued for, which Egret's attempt limit counts by.
   */
  environment?: string
  /**
   * The enrolment proof: HMAC-SHA256 under the install command's enrolment proof secret, over the server public key as PKIX DER followed by a line with the suite value, as standard base64. Never the secret itself.
   */
  proof?: string
  /**
   * This server's public origin from BAORI_CONNECTOR_ORIGIN: scheme and host, and a port only if one is used, with no path, query, userinfo or trailing slash. https, or http for localhost only. Left out when the server has no public origin.
   */
  server_origin?: string
  /**
   * The name this server reports and checks viewing links and statements against: BAORI_SERVER_NAME, else the host of server_origin with its port. Sent only beside server_origin.
   */
  server_name?: string
}

/**
 * An environment of the current trust policy, or production.
 */
export interface ConfigUploadRequest {
  environment: Environment
  content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json'
  content_length?: number
}

/**
 * A request to create one location in the customer's own cloud account and attach its environments (OQ-6). Signed by a key of the current trust policy and sent as a Sigstore bundle v0.3 whose DSSE envelope has payload type application/vnd.baori.location-request.v1+json, to PUT /_baori/v1/locations/{location} and PUT /_baori/v1/locations/{location}/environments/{environment}. It names places only and never carries key material: no memory key, secret, password, token or credential is accepted, by any field name. The memory key of each environment is made inside the gate and never leaves it. It works once and expires at most 300 seconds after issued_at; the server allows 5 seconds of clock skew.
 */
export interface LocationRequest {
  /**
   * The location to create; it equals the path location.
   */
  location: string
  /**
   * The customer's cloud account the location lives in, such as a 12-digit AWS account id.
   */
  account: string
  /**
   * The cloud region of the location, such as eu-west-1.
   */
  region: string
  /**
   * The environments to attach, each by name. An attach call names one of them in its path.
   */
  environments: LocationEnvironment[]
  /**
   * At least 128 random bits in base64url without padding; a nonce seen again before expires_at is refused with location-request-replayed.
   */
  nonce: string
  /**
   * When the request was signed.
   */
  issued_at: string
  /**
   * At most 300 seconds after issued_at; else location-request-expired.
   */
  expires_at: string
  contract_version: '1'
}
/**
 * One environment to attach to the location.
 */
export interface LocationEnvironment {
  /**
   * The environment name, as the trust policy names it.
   */
  name: string
  /**
   * True for production: its run database has deletion protection, and the call needs a present person.
   */
  production: boolean
  /**
   * How many days its log groups keep events, from the list AWS allows. Left out, it is 7 in staging and 30 in production.
   */
  log_retention_days?:
    | 1
    | 3
    | 5
    | 7
    | 14
    | 30
    | 60
    | 90
    | 120
    | 150
    | 180
    | 365
    | 400
    | 545
    | 731
    | 1096
    | 1827
    | 2192
    | 2557
    | 2922
    | 3288
    | 3653
}

/**
 * A location name.
 */
export type Location = string
/**
 * An environment of the current trust policy, or production.
 */
export interface LocationUploadRequest {
  location: Location
  environment?: Environment
  content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json'
  content_length?: number
}

/**
 * How the guard divides long loops on one host: how many items run at once, how often a checkpoint is written and how long one invocation works before it hands over. It is one file at a fixed path in the runtime image, covered by the image signature, and is read once when the guard starts. It holds numbers in bounds and never code, a path or an address. A dial left out keeps the guard's own default, and with no file every dial does. A project cannot set it.
 */
export interface SlicePolicy {
  /**
   * Slice policy format version.
   */
  contract_version: '1'
  /**
   * The most items of a for each loop that run at once; 4 when left out. A loop that runs in order always has one.
   */
  lanes?: number
  /**
   * The longest a loop runs between two checkpoints, in seconds; 60 when left out.
   */
  checkpoint_seconds?: number
  /**
   * How long one invocation with an end works before it hands the run over, in seconds. When left out it works until its time runs low.
   */
  slice_seconds?: number
}

/**
 * One operation asked of a location gate for the parts of the customer's cloud Baori runs. It is signed by Egret's gate key or a person's key of the current trust policy and sent as a Sigstore bundle v0.3 whose DSSE envelope has payload type application/vnd.baori.gate-request.v1+json, to POST /_baori/v1/locations/{location}/operations. It names an operation of the closed list, places and choices, and never carries an account, an ARN, an address, a capacity, a command or key material. It works once and expires at most 300 seconds after issued_at, which the reader checks beside this schema; a retry is signed afresh with a new nonce and the same idempotency_key.
 */
export interface GateRequest {
  /**
   * What to do. Egret's key may ask all but the last three, which only a person's key may: emergency_stop.release, pinned_runs.choose and egret_access.restore. In production running.remove also needs a present person. Any other name is refused with gate-operation-not-offered, before the shape is read.
   */
  operation:
    | 'sleep.set'
    | 'run_database.wake'
    | 'console.wake'
    | 'lifecycle.set'
    | 'running.remove'
    | 'emergency_stop.raise'
    | 'pinned_runs.read'
    | 'egret_access.end'
    | 'emergency_stop.release'
    | 'pinned_runs.choose'
    | 'egret_access.restore'
  /**
   * The server this request is for: the server fingerprint the connector prints, as 64 lowercase hex characters. Another server refuses it with gate-other-server.
   */
  server: string
  /**
   * The location; it equals the path location, or the request is refused with location-other-location.
   */
  location: string
  /**
   * The environment the operation acts on. It is left out for egret_access.end and egret_access.restore, which cover every environment of the location, and required for every other operation.
   */
  environment?: string
  /**
   * The choices of an operation that takes any: mode for sleep.set, run_folder_days for lifecycle.set, release_digest and choice for pinned_runs.choose. Every other operation has no values.
   */
  values?: {
    /**
     * pause lets the run database pause after 300 idle seconds; stay_awake keeps it on.
     */
    mode?: 'pause' | 'stay_awake'
    /**
     * How many days a run folder is kept after its run is resolved.
     */
    run_folder_days?: number
    /**
     * The one release whose waiting runs the choice is about.
     */
    release_digest?: string
    /**
     * keep lets its waiting runs go on beside one version more; cancel ends them as stopped.
     */
    choice?: 'keep' | 'cancel'
  }
  /**
   * Names this one wish. The same key with the same operation, environment and values answers the outcome kept for 24 hours; with others it is refused with gate-idempotency-mismatch.
   */
  idempotency_key: string
  /**
   * At least 128 random bits in base64url without padding; a nonce seen before is refused with gate-request-replayed, also after a failure in the cloud.
   */
  nonce: string
  /**
   * When the request was signed.
   */
  issued_at: string
  /**
   * At most 300 seconds after issued_at; else gate-request-expired.
   */
  expires_at: string
  contract_version: '1'
}

/**
 * A location name.
 */
export interface GateUploadRequest {
  location: Location
  content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json'
  content_length?: number
}

/**
 * Which releases still have runs that are not finished in one environment, so nobody removes or replaces what a waiting run needs. It is the answer of the gate operation pinned_runs.read and of guard pins. It holds counts and times only: never a run id, an input, a result or a person.
 */
export interface PinnedRuns {
  /**
   * Pinned runs format version.
   */
  contract_version: '1'
  /**
   * One entry for each release a run that is not finished started on, the release of the oldest run first. A release with no such run is not listed.
   */
  releases: PinnedRelease[]
  /**
   * True when more than 100 releases have such runs and the rest are left out.
   */
  more: boolean
  /**
   * The runs that are not finished and carry no release, started before releases were recorded. Left out when there are none. While it is here nobody can say which release those runs need.
   */
  unrecorded?: {
    /**
     * How many of its runs are not finished: running, waiting, parked, queued or held.
     */
    runs: number
    /**
     * When the oldest of them started.
     */
    oldest_started_at: string
  }
}
/**
 * One release and the runs that started on it and are not finished.
 */
export interface PinnedRelease {
  /**
   * The release the runs started on.
   */
  release_digest: string
  /**
   * How many of its runs are not finished: running, waiting, parked, queued or held.
   */
  runs: number
  /**
   * When the oldest of them started.
   */
  oldest_started_at: string
  /**
   * True when a person signed keep for this release, so one version more may hold waiting runs, 10 at most. Left out otherwise.
   */
  kept?: boolean
}

/**
 * The names of the CUSTOM events Baori emits, from the CUSTOM name enum in events.json.
 */
export const customEventNames = [
  'approval.requested',
  'approval.reminded',
  'approval.escalated',
  'approval.answered',
  'gate.stopped',
  'cost.updated',
  'budget.stopped',
  'model.attempt',
  'data.flow',
  'guard.blocked',
  'notify.sent',
  'agent.started',
  'agent.finished',
  'wait.started',
  'wait.ended',
  'fallback.used',
  'approval.skipped',
  'write.sent',
  'write.reconciled',
  'run.parked',
  'approval.bound',
  'approval.refused',
  'approval.expired',
  'budget.raised',
  'budget.finish_allowed',
  'model.text',
  'connector.called',
  'approval.answer_refused',
  'memory.recalled',
  'memory.remembered',
  'memory.forgotten',
  'knowledge.searched',
  'knowledge.synced',
  'eval.scored',
  'control.applied',
  'model.mode',
  'loop.checkpoint',
  'work.near_ceiling',
  'loop.restarted',
  'research.round',
  'lesson.proposed',
  'lesson.answered',
  'lesson.applied',
  'lesson.rewrite_failed',
  'lesson.ticketed',
  'entry.undone',
  'picture.filed',
  'thing.stuck',
  'happening.unhandled',
] as const

export type CustomEventName = (typeof customEventNames)[number]

/** Why a run parks, from the reason enum of run.parked in events.json. */
export const parkReasons = ['budget', 'unknown-write', 'version-unavailable'] as const

export type ParkReason = (typeof parkReasons)[number]

/** The B7 table, word for word, from the controlTable const in controls.json. */
export const controlTableData: ControlTable = {
  columns: [
    { id: 'newRuns', name: 'New runs' },
    { id: 'runningWork', name: 'Running work' },
    { id: 'parkedRuns', name: 'Parked runs' },
    { id: 'schedules', name: 'Schedules' },
    { id: 'ticketsThatArrive', name: 'Tickets that arrive' },
  ],
  rows: [
    {
      action: 'pause',
      name: 'Pause',
      undo: 'unpause',
      undoName: 'Unpause',
      cells: {
        newRuns: 'Queued for later',
        runningWork: 'Finishes',
        parkedRuns: 'Keep waiting',
        schedules: 'Skipped, shown as skipped',
        ticketsThatArrive: 'Accepted; resumes after unpause',
      },
    },
    {
      action: 'stop',
      name: 'Stop',
      undo: 'undoStop',
      undoName: 'Undo stop',
      cells: {
        newRuns: 'Refused',
        runningWork: 'Stops at the next checkpoint',
        parkedRuns: 'Cancelled, with a reason',
        schedules: 'Off',
        ticketsThatArrive: 'Refused',
      },
    },
    {
      action: 'emergencyStop',
      name: 'Emergency stop',
      undo: 'undoEmergencyStop',
      undoName: 'Undo emergency stop',
      cells: {
        newRuns: 'Refused at once',
        runningWork: 'Stops at the next checkpoint',
        parkedRuns: 'Held, not cancelled',
        schedules: 'Off',
        ticketsThatArrive: 'Held',
      },
    },
  ],
}

/** The settings table, row for row, from the settingTable const in code-settings.json. */
export const settingTableData: SettingTable = [
  {
    key: 'host.on',
    name: 'Host',
    type: 'switch',
    unit: 'on-off',
    bounds: { min: 0, max: 1 },
    layer: 'environment',
    target: 'host',
    change: 'on-is-wider',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'budget.run.money',
    name: 'Budget per run',
    type: 'money',
    unit: 'minor-units',
    bounds: { min: 0, max: 100000000000 },
    layer: 'environment',
    target: 'agent',
    change: 'higher-is-wider',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'budget.month.money',
    name: 'Budget per month',
    type: 'money',
    unit: 'minor-units',
    bounds: { min: 0, max: 100000000000 },
    layer: 'environment',
    target: 'agent',
    change: 'higher-is-wider',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'budget.park.most',
    name: 'Highest raise while parked',
    type: 'money',
    unit: 'minor-units',
    bounds: { min: 0, max: 100000000000 },
    layer: 'environment',
    target: 'agent',
    change: 'higher-is-wider',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'budget.park.wait',
    name: 'Parked run waits',
    type: 'duration',
    unit: 'seconds',
    bounds: { min: 60, max: 2592000 },
    layer: 'environment',
    target: 'agent',
    change: 'unknown',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'approval.count',
    name: 'Approvers needed',
    type: 'integer',
    unit: 'approvers',
    bounds: { min: 0, max: 10 },
    layer: 'environment',
    target: 'step',
    change: 'higher-is-narrower',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'approval.roles',
    name: 'Approver roles',
    type: 'roles',
    unit: 'roles',
    bounds: { min: 1, max: 10 },
    layer: 'environment',
    target: 'step',
    change: 'more-is-wider',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'approval.remind_after',
    name: 'First reminder after',
    type: 'duration',
    unit: 'seconds',
    bounds: { min: 60, max: 2592000 },
    layer: 'environment',
    target: 'step',
    change: 'higher-is-wider',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'approval.escalate_after',
    name: 'Escalate after',
    type: 'duration',
    unit: 'seconds',
    bounds: { min: 60, max: 2592000 },
    layer: 'environment',
    target: 'step',
    change: 'higher-is-wider',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'approval.escalate_to',
    name: 'Escalate to',
    type: 'roles',
    unit: 'roles',
    bounds: { min: 0, max: 10 },
    layer: 'environment',
    target: 'step',
    change: 'more-is-wider',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'approval.channel',
    name: 'Approval channel',
    type: 'channel',
    unit: 'characters',
    bounds: { min: 1, max: 32 },
    layer: 'environment',
    target: 'step',
    change: 'unknown',
    starts_from: 'code',
    status: 'ready',
  },
  {
    key: 'pause',
    name: 'Pause',
    type: 'switch',
    unit: 'on-off',
    bounds: { min: 0, max: 1 },
    layer: 'environment',
    target: 'agent',
    change: 'on-is-narrower',
    starts_from: 'framework',
    framework_start: false,
    status: 'ready',
  },
  {
    key: 'runs.max_per_day',
    name: 'Most runs per day',
    type: 'integer',
    unit: 'runs-per-day',
    bounds: { min: 1, max: 10000000 },
    layer: 'environment',
    target: 'agent',
    change: 'higher-is-wider',
    starts_from: 'framework',
    framework_start: 10000000,
    status: 'ready',
  },
  {
    key: 'step.model',
    name: 'Model',
    type: 'model',
    unit: 'characters',
    bounds: { min: 1, max: 128 },
    layer: 'environment',
    target: 'step',
    change: 'unknown',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'schedule.when',
    name: 'Schedule',
    type: 'schedule',
    unit: 'characters',
    bounds: { min: 9, max: 100 },
    layer: 'environment',
    target: 'agent',
    change: 'unknown',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'schedule.label',
    name: 'Schedule label',
    type: 'label',
    unit: 'characters',
    bounds: { min: 1, max: 80 },
    layer: 'environment',
    target: 'agent',
    change: 'label',
    starts_from: 'code',
    status: 'waiting',
  },
  {
    key: 'alert.route',
    name: 'Alert route',
    type: 'route',
    unit: 'characters',
    bounds: { min: 6, max: 70 },
    layer: 'environment',
    target: 'agent',
    change: 'unknown',
    starts_from: 'code',
    status: 'waiting',
  },
]

/** $defs.payloadType of schema/common.json, in its order. */
export const payloadTypes = [
  'application/vnd.baori.release.v1+json',
  'application/vnd.baori.trust-policy.v1+json',
  'application/vnd.baori.receipt.v1+json',
  'application/vnd.baori.c9.desired-state.v1+json',
  'application/vnd.baori.c9.permission-snapshot.v1+json',
  'application/vnd.baori.c9.sync-call.v1+json',
  'application/vnd.baori.c9.observed-state.v1+json',
  'application/vnd.baori.c9.key-rotation.v1+json',
  'application/vnd.baori.c9.trusted-root.v1+json',
  'application/vnd.baori.c9.identity-statement.v1+json',
  'application/vnd.baori.c9.confirmation.v1+json',
  'application/vnd.baori.approval-statement.v1+json',
  'application/vnd.baori.erase-request.v1+json',
  'application/vnd.baori.c9.egret-statement.v1+json',
  'application/vnd.baori.people-document.v1+json',
  'application/vnd.baori.rollback-request.v1+json',
  'application/vnd.baori.c9.view-link.v1+json',
  'application/vnd.baori.pull-request.v1+json',
  'application/vnd.baori.run-log-read.v1+json',
  'application/vnd.baori.licence.v1+json',
  'application/vnd.baori.config-version.v1+json',
  'application/vnd.baori.location-request.v1+json',
  'application/vnd.baori.gate-request.v1+json',
  'application/vnd.baori.crypto-export.v1+json',
] as const

/** $defs.signatureRefusal of schema/common.json, in its order. */
export const refusalCodes = [
  'wrong-key',
  'changed-bytes',
  'wrong-payload-type',
  'trusted-root-expired',
  'trusted-root-older',
  'identity-name-only',
  'identity-mismatch',
  'unsupported-key',
  'malformed-envelope',
  'jws-refused',
] as const

/** $defs.signatureScheme of schema/common.json, in its order. */
export const signatureSchemes = [
  'ecdsa-p256-sha256',
  'rsa-pkcs1v15-sha256',
  'rsa-pss-sha256',
] as const
