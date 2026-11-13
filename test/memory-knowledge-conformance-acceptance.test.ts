import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const memoryDriver = 'internal/memory/fake/TestMemoryConformanceDriverChecksOnTheFake/'
const memoryGuard = 'internal/memory/fake/TestMemoryConformanceGuardChecksOnTheFake/'
const knowledgeDriver = 'internal/knowledge/fake/TestKnowledgeConformanceDriverChecksOnTheFake/'
const knowledgeGuard = 'internal/knowledge/fake/TestKnowledgeConformanceGuardChecksOnTheFake/'
const refundStreams = goProof('internal/engine/TestEveryRefundRunStaysIdenticalEventForEvent')
const keptStore = 'TestConformanceRestartCheckRunsAndPassesOnADriverThatKeepsItsStore/'

void test(
  'AC-4: memory driver check 1, what is put comes back unchanged with its version',
  goProof(`${memoryDriver}1_what_is_put_comes_back_unchanged_with_its_version`),
)

void test(
  'AC-5: memory driver check 2, of two writers on one version exactly one wins',
  goProof(`${memoryDriver}2_of_two_writers_on_one_version_exactly_one_wins`),
)

void test(
  'AC-7: memory driver check 4, delete subject removes it in its tenant only',
  goProof(`${memoryDriver}4_delete_subject_removes_everything_about_it_in_its_tenant_only`),
)

void test(
  'AC-9: memory driver check 6, scan expired returns only what is past its date',
  goProof(`${memoryDriver}6_scan_expired_returns_only_what_is_past_its_date`),
)

void test(
  'AC-13: memory guard check 1, increment counts once when the write is retried',
  goProof(`${memoryGuard}1_increment_counts_once_when_the_write_is_retried`),
)

void test(
  "AC-14: memory guard check 2, append stops at the maximum with the guard's date",
  goProof(
    `${memoryGuard}2_append_stops_at_the_shape's_maximum_and_each_item_carries_the_guard's_date`,
  ),
)

void test(
  'AC-15: memory guard check 3, a write past the size cap is refused, not cut short',
  goProof(`${memoryGuard}3_a_write_past_the_size_cap_is_refused,_not_cut_short`),
)

void test(
  'AC-16: memory guard check 4, a subject named from an untrusted value is refused',
  goProof(`${memoryGuard}4_a_subject_named_from_an_untrusted_value_is_refused`),
)

void test(
  'AC-17: memory guard check 5, a field from untrusted input comes back untrusted in a later run',
  goProof(
    `${memoryGuard}5_a_field_written_from_untrusted_input_comes_back_untrusted_in_a_later_run`,
  ),
)

void test(
  'AC-18: memory guard check 6, a subject with the do-not-remember marker is not written',
  goProof(`${memoryGuard}6_a_subject_with_the_do-not-remember_marker_is_not_written`),
)

void test(
  'AC-20: memory guard check 8, no event carries a subject id',
  goProof(`${memoryGuard}8_no_event_carries_a_subject_id`),
)

void test(
  'AC-21: memory guard check 9, erase removes the records and the stored run content',
  goProof(
    `${memoryGuard}9_erase_removes_the_subject's_records_and_the_stored_content_of_the_runs_that_touched_it`,
  ),
)

void test(
  'AC-23: knowledge driver check 1, what is stored comes back whole',
  goProof(
    `${knowledgeDriver}1_what_is_stored_comes_back_whole_with_address,_source,_data_class_and_version`,
  ),
)

void test(
  'AC-24: knowledge driver check 2, a new version replaces the old passages and leaves nothing',
  goProof(`${knowledgeDriver}2_a_new_version_replaces_the_old_passages_and_leaves_nothing_behind`),
)

void test(
  'AC-25: knowledge driver check 3, delete document removes its passages in its tenant only',
  goProof(`${knowledgeDriver}3_delete_document_removes_all_its_passages_in_its_tenant_only`),
)

void test(
  "AC-27: knowledge driver check 5, two tenants never see each other's passages",
  goProof(`${knowledgeDriver}5_two_tenants_never_see_each_other's_passages_in_any_search`),
)

void test(
  'AC-28: knowledge driver check 6, search by words finds and scores a passage',
  goProof(`${knowledgeDriver}6_search_by_words_finds_a_passage_holding_the_words_and_scores_it`),
)

void test(
  'AC-29: knowledge driver check 7, a words-only driver is never asked to search by meaning',
  goProof(`${knowledgeDriver}7_a_driver_that_does_not_declare_search_by_meaning_is_never_asked`),
)

void test(
  "AC-30: knowledge driver check 8, a subject filter returns only that subject's passages",
  goProof(`${knowledgeDriver}8_a_subject_filter_returns_only_that_subject's_passages`),
)

void test(
  'AC-31: knowledge driver check 9, list and count per set, source and tenant',
  goProof(`${knowledgeDriver}9_list_and_count_are_correct_per_set,_per_source_and_per_tenant`),
)

void test(
  'AC-33: knowledge guard check 1, a result never exceeds the budget',
  goProof(`${knowledgeGuard}1_a_result_never_exceeds_the_budget`),
)

void test(
  'AC-34: knowledge guard check 2, a passage is never cut and the weakest is dropped whole',
  goProof(`${knowledgeGuard}2_a_passage_is_never_cut_and_the_weakest_is_dropped_whole`),
)

void test(
  'AC-35: knowledge guard check 3, every passage carries its source, address, data class and date',
  goProof(`${knowledgeGuard}3_every_passage_carries_its_source,_address,_data_class_and_date`),
)

void test(
  'AC-36: knowledge guard check 4, everything returned is marked untrusted',
  goProof(`${knowledgeGuard}4_everything_returned_is_marked_untrusted`),
)

void test(
  'AC-37: knowledge guard check 5, a source looser than its set is refused at sync',
  goProof(`${knowledgeGuard}5_a_source_or_document_looser_than_its_set_is_refused_at_sync`),
)

void test(
  'AC-38: knowledge guard check 6, when nothing fits well enough the search returns nothing',
  goProof(`${knowledgeGuard}6_when_nothing_fits_well_enough_the_search_returns_nothing`),
)

void test(
  'AC-39: knowledge guard check 7, two near-identical passages count once',
  goProof(`${knowledgeGuard}7_two_near-identical_passages_count_once`),
)

void test(
  'AC-40: knowledge guard check 8, fakes mode searches a folder by words and calls no model',
  goProof(
    `${knowledgeGuard}8_no_model_is_called_in_fakes_mode_and_a_folder_source_is_searched_by_words`,
  ),
)
interface GoEvent {
  Action?: string
  Test?: string
  Output?: string
}

const skippedWith = (pkg: string, top: string, sub: string): { action: string; said: string } => {
  const out = execFileSync(
    'go',
    ['test', '-count=1', '-json', '-run', `^${top}$/^${sub}$`, `./${pkg}`],
    { cwd: join(root, 'runtime'), encoding: 'utf8', maxBuffer: 2 ** 26 },
  )
  const events = out
    .split('\n')
    .filter((line) => line.startsWith('{'))
    .map((line) => JSON.parse(line) as GoEvent)
    .filter((event) => event.Test === `${top}/${sub}`)
  const ended = events.find((event) => ['pass', 'fail', 'skip'].includes(event.Action ?? ''))
  return {
    action: ended?.Action ?? '',
    said: events.map((event) => event.Output ?? '').join(''),
  }
}

void test('AC-11: memory driver check 8 skips the fake as not durable', () => {
  const run = skippedWith(
    'internal/memory/fake',
    'TestMemoryConformanceDriverChecksOnTheFake',
    '8_a_durable_driver_keeps_everything_across_a_restart',
  )
  assert.equal(run.action, 'skip')
  assert.match(run.said, /not durable/)
})

void test(
  'AC-11: memory driver check 8 passes across a restart on a driver that keeps its store',
  goProof(`internal/memory/fake/${keptStore}8_a_durable_driver_keeps_everything_across_a_restart`),
)

void test('AC-32: knowledge driver check 10 skips the fake as not durable', () => {
  const run = skippedWith(
    'internal/knowledge/fake',
    'TestKnowledgeConformanceDriverChecksOnTheFake',
    '10_a_durable_driver_keeps_everything_across_a_restart',
  )
  assert.equal(run.action, 'skip')
  assert.match(run.said, /not durable/)
})

void test(
  'AC-32: knowledge driver check 10 passes across a restart on a driver that keeps its store',
  goProof(
    `internal/knowledge/fake/${keptStore}10_a_durable_driver_keeps_everything_across_a_restart`,
  ),
)

void test('AC-1: the suites run on Node 25 or later and the runtime builds with no network', () => {
  assert.ok(Number(process.versions.node.split('.')[0]) >= 25, process.versions.node)
  const build = spawnSync('go', ['build', './...'], {
    cwd: join(root, 'runtime'),
    encoding: 'utf8',
    env: { ...process.env, GOPROXY: 'off', GOFLAGS: '-mod=mod' },
  })
  assert.equal(build.status, 0, build.stderr)
})

void test('AC-2: ruling A applies to every agent, the refund streams stay green and the log records it', async () => {
  await refundStreams()
  const log = readFileSync(join(root, 'docs/decisions-during-build.md'), 'utf8')
  assert.match(log, /ruling A applies to every agent.*D-01M783Q9TKJSJ0YM058XQPH18A/)
  assert.match(log, /\*\*Ruling A, the trade-off taken:\*\*/)
  const build = readFileSync(join(root, 'packages/baori/src/compile/build-plan.ts'), 'utf8')
  assert.match(build, /const input = stampInputTrust\(/)
})
