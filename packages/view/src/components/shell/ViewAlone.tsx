import type { ReactElement } from 'react'

import { useApp } from '../../hooks/use-app.js'
import { App } from '../App.js'

/**
 * The Living view with no console around it: the framed pane's page and the single-file story. With no console
 * sidebar to carry the lockup, the rail names Baori.
 */
export const ViewAlone = (): ReactElement => <App model={useApp()} named />
