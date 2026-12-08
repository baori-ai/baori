import type { ReactElement } from 'react'

import {
  CRYPTO_WORDS,
  agreedOf,
  dayOf,
  rotationOf,
  type CryptoReport,
} from '../../data/crypto/crypto-api.js'

export interface ConnectionTableProps {
  readonly report: CryptoReport
}

const connections = (report: CryptoReport): ReactElement => (
  <table className="crypto-table" data-crypto="connections">
    <caption>What each connection agreed</caption>
    <thead>
      <tr>
        <th scope="col">Destination</th>
        <th scope="col">Class</th>
        <th scope="col">Agreed</th>
        <th scope="col">Seen</th>
      </tr>
    </thead>
    <tbody>
      {report.connections.length === 0 ? (
        <tr>
          <td colSpan={4}>{CRYPTO_WORDS.noAgreement}</td>
        </tr>
      ) : (
        report.connections.map((row) => (
          <tr key={`${row.class}/${row.destination}`}>
            <th scope="row">{row.destination}</th>
            <td>{row.class}</td>
            <td>{agreedOf(row)}</td>
            <td>{dayOf(row.observedAt)}</td>
          </tr>
        ))
      )}
    </tbody>
  </table>
)

const keys = (report: CryptoReport): ReactElement => (
  <table className="crypto-table" data-crypto="keys">
    <caption>Keys</caption>
    <thead>
      <tr>
        <th scope="col">Purpose</th>
        <th scope="col">Key id</th>
        <th scope="col">Algorithm</th>
        <th scope="col">Rotation</th>
      </tr>
    </thead>
    <tbody>
      {report.keys.map((row) => (
        <tr key={row.keyId} data-overdue={row.overdue}>
          <th scope="row">{row.purpose}</th>
          <td>{row.keyId}</td>
          <td>{row.algorithm}</td>
          <td>{rotationOf(row)}</td>
        </tr>
      ))}
    </tbody>
  </table>
)

/** What each connection really agreed, and the keys with their rotation state. Key ids only. */
export const ConnectionTable = ({ report }: ConnectionTableProps): ReactElement => (
  <>
    {connections(report)}
    {keys(report)}
  </>
)
