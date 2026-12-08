import assert from 'node:assert/strict'
import { test } from 'node:test'

import { controlTable, type Controls } from '@baori/contract'

import { Sidebar } from '../src/components/shell/Sidebar.js'
import { choiceAfter } from '../src/components/shell/choice-keys.js'
import {
  documentTitle,
  FIRST_PAGE,
  GROUPS,
  pagesIn,
  pageNamed,
  pageOf,
  PAGES,
  type PageId,
} from '../src/state/shell/pages.js'
import { runtimeLine, workspaceLine } from '../src/state/shell/workspace-words.js'
import { render } from './draw-support.js'

const look = {
  theme: 'system',
  motion: 'system',
  pickTheme: () => true,
  pickMotion: () => true,
} as const

void test('AC-11 FR-13: each destination has its own hash, Living view first', () => {
  assert.deepEqual(
    PAGES.map(({ id, title, hash }) => [id, title, hash]),
    [
      ['living-view', 'Living view', '#living-view'],
      ['needs', 'Needs you', '#needs'],
      ['runs', 'Run history', '#runs'],
      ['policies', 'Policies', '#policies'],
      ['learned', 'What Momo learned', '#learned'],
      ['source', 'Source', '#source'],
      ['controls', 'Controls', '#controls'],
      ['crypto', 'Crypto', '#crypto'],
      ['settings', 'Settings', '#settings'],
    ],
  )
  assert.equal(pageOf('#settings'), 'settings')
  assert.equal(pageOf('#living-view'), 'living-view')
  assert.equal(FIRST_PAGE.id, 'living-view')
})

void test('AC-12 AC-13 AC-14 FR-14: an empty, unknown, later or hostile hash opens the Living view', () => {
  for (const hash of [
    '',
    '#',
    '#run',
    '#needs-you',
    '#setings',
    '#Settings',
    '#settings/x',
    '#<img src=x>',
    '#../../etc',
  ]) {
    assert.equal(pageOf(hash), 'living-view', hash)
  }
  assert.equal(pageNamed('nowhere' as PageId), FIRST_PAGE)
})

void test('FR-15: the tab title names the page', () => {
  assert.equal(documentTitle('settings'), 'Settings · Baori')
  assert.equal(documentTitle('living-view'), 'Living view · Baori')
})

void test('AC-35: the workspace card reads Local · fakes on fakes and the live words when models are live', () => {
  assert.equal(workspaceLine({ mode: 'fakes' }), 'Local · fakes')
  assert.equal(workspaceLine({ mode: 'live', models: 'live' }), 'Local · live models, real tokens')
  assert.equal(workspaceLine({ mode: 'live' }), 'Local · live')
  assert.equal(workspaceLine({}), 'Local · starting')
  assert.equal(runtimeLine({ mode: 'fakes' }), 'Local runtime · fakes')
  assert.equal(workspaceLine({ mode: '<b>hostile</b>' }), 'Local · live')
})

void test('AC-12 FR-11 FR-12: the sidebar holds the lockup, the mode line, each page as a link and the theme switch', () => {
  const markup = render(Sidebar, { page: 'settings', state: { mode: 'fakes' }, look })
  assert.match(markup, /data-lockup="yes"><svg[^]*<\/svg>Baori<\/p>/)
  assert.match(markup, /data-workspace="yes">Local · fakes</)
  assert.match(
    markup,
    /href="#living-view"[^>]*data-destination="living-view"><svg[^]*?<\/svg>Living view<\/a>/,
  )
  assert.match(markup, /href="#settings" aria-current="page" data-destination="settings"><svg/)
  assert.equal(markup.split('aria-current').length - 1, 1)
  assert.match(markup, /role="radiogroup" aria-labelledby="sidebar-theme"/)
  assert.match(markup, /role="radio" aria-checked="true" tabindex="0" data-value="system">System</)
  assert.match(markup, /Local runtime · fakes/)
  assert.doesNotMatch(markup, /personality/)
  assert.match(markup, /href="#policies" data-destination="policies"><svg[^]*?<\/svg>Policies<\/a>/)
  assert.match(markup, /href="#controls" data-destination="controls"><svg[^]*?<\/svg>Controls<\/a>/)
})

void test('AC-24 FR-18: arrow keys move the choice round the group, Home and End go to its ends', () => {
  assert.equal(choiceAfter('ArrowRight', 0, 3), 1)
  assert.equal(choiceAfter('ArrowDown', 2, 3), 0)
  assert.equal(choiceAfter('ArrowLeft', 0, 3), 2)
  assert.equal(choiceAfter('ArrowUp', 1, 3), 0)
  assert.equal(choiceAfter('Home', 2, 3), 0)
  assert.equal(choiceAfter('End', 0, 3), 2)
  assert.equal(choiceAfter('Tab', 0, 3), undefined)
  assert.equal(choiceAfter(' ', 0, 3), undefined)
})

const readOf = (action: Controls['state']['action']): Controls => ({
  state: { action, revision: 1 },
  table: controlTable,
})

void test('AC-1 FR-1: pages sit in the mock groups, in order, and every page names its group', () => {
  assert.deepEqual(GROUPS, ['work', 'rules', 'system'])
  assert.deepEqual(
    GROUPS.flatMap((group) => pagesIn(group).map((page) => page.id)),
    PAGES.map((page) => page.id),
  )
})

void test('AC-3 FR-2: the footer names the guard state from the shared read and links to Controls', () => {
  const words = [
    [readOf('none'), 'All agents running'],
    [readOf('pause'), 'Paused'],
    [readOf('stop'), 'Stopped'],
    [readOf('emergencyStop'), 'Emergency stop'],
    [undefined, 'The control state is unknown'],
  ] as const
  for (const [controls, said] of words) {
    const markup = render(Sidebar, {
      page: 'living-view',
      state: { mode: 'fakes' },
      look,
      controls,
    })
    assert.match(
      markup,
      /<a class="guard-state" href="#controls" data-guard-state="[a-zA-Z]+"><span class="guard-dot" aria-hidden="true"><\/span>/,
    )
    assert.ok(markup.includes(`<span>${said}`), said)
  }
})

void test('AC-4: a count names the link with its waiting number and shows a badge hidden from readers', () => {
  const markup = render(Sidebar, {
    page: 'living-view',
    state: { mode: 'fakes' },
    look,
    counts: { settings: 2 },
  })
  assert.match(markup, /<span class="sr-only">2 waiting<\/span>/)
  assert.doesNotMatch(markup, /aria-label="Settings/)
  assert.match(markup, /<span class="nav-badge" aria-hidden="true" data-badge="2">2<\/span>/)
})
