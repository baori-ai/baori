import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Sidebar } from '../src/components/shell/Sidebar.js'
import { choiceAfter } from '../src/components/shell/choice-keys.js'
import {
  documentTitle,
  FIRST_PAGE,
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
    '#runs',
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
  assert.doesNotMatch(markup, /Needs you|Run history|Policies|Controls|personality/)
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
