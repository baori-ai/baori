import * as React from 'react'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import { ConnectionTable } from '../../src/components/crypto/ConnectionTable.js'
import { JobTable } from '../../src/components/crypto/JobTable.js'
import type { CryptoReport } from '../../src/data/crypto/crypto-api.js'

// Run from the repository root, tsx reads no jsx setting and compiles with React.createElement.
;(globalThis as { React?: unknown }).React = React

/** The words the crypto page's two tables show for one report, with the markup taken out. */
export const cryptoPageWords = (report: CryptoReport): string =>
  (
    renderToStaticMarkup(createElement(JobTable, { report })) +
    renderToStaticMarkup(createElement(ConnectionTable, { report }))
  )
    .replace(/<[^>]*>/g, ' ')
    .replace(/\s+/g, ' ')
