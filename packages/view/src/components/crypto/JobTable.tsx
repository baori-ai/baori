import type { ReactElement } from 'react'

import { CRYPTO_WORDS, relockOf, type CryptoReport } from '../../data/crypto/crypto-api.js'

export interface JobTableProps {
  readonly report: CryptoReport
}

const facts = (report: CryptoReport): ReactElement => (
  <dl className="crypto-facts">
    <dt>Suite</dt>
    <dd>{report.suite}</dd>
    <dt>Floor</dt>
    <dd>{report.floor}</dd>
    <dt>Floor in use</dt>
    <dd>{report.effectiveFloor}</dd>
    <dt>Request locks</dt>
    <dd>{String(report.strict.requestLocks)}</dd>
    <dt>Spare algorithm</dt>
    <dd>{report.spareText}</dd>
    <dt>Key store</dt>
    <dd>
      {report.keyStore.backend}, {report.keyStore.persistent ? 'persistent' : 'not persistent'}
    </dd>
    <dt>Records with a single customer lock</dt>
    <dd>{String(report.singleLockRecords)}</dd>
    <dt>Re-lock</dt>
    <dd>{relockOf(report.relock)}</dd>
  </dl>
)

const jobs = (report: CryptoReport): ReactElement => (
  <table className="crypto-table" data-crypto="jobs">
    <caption>Jobs and the algorithm doing each</caption>
    <thead>
      <tr>
        <th scope="col">Job</th>
        <th scope="col">Algorithm</th>
      </tr>
    </thead>
    <tbody>
      {report.jobs.map((row) => (
        <tr key={row.job}>
          <th scope="row">{row.job}</th>
          <td>{row.algorithm}</td>
        </tr>
      ))}
    </tbody>
  </table>
)

const stillAccepted = (report: CryptoReport): ReactElement => (
  <table className="crypto-table" data-crypto="still-accepted">
    <caption>Still accepted until</caption>
    <thead>
      <tr>
        <th scope="col">Job</th>
        <th scope="col">Algorithm</th>
        <th scope="col">Ends</th>
      </tr>
    </thead>
    <tbody>
      {report.stillAccepted.length === 0 ? (
        <tr>
          <td colSpan={3}>{CRYPTO_WORDS.none}</td>
        </tr>
      ) : (
        report.stillAccepted.map((row) => (
          <tr key={`${row.job}/${row.algorithm}`}>
            <th scope="row">{row.job}</th>
            <td>{row.algorithm}</td>
            <td>{row.endDate}</td>
          </tr>
        ))
      )}
    </tbody>
  </table>
)

const vendors = (report: CryptoReport): ReactElement => (
  <table className="crypto-table" data-crypto="vendors">
    <caption>Vendor schemes</caption>
    <thead>
      <tr>
        <th scope="col">Name</th>
        <th scope="col">Algorithm</th>
        <th scope="col">In use</th>
      </tr>
    </thead>
    <tbody>
      {report.vendorSchemes.map((row) => (
        <tr key={row.name}>
          <th scope="row">{row.name}</th>
          <td>{row.algorithm}</td>
          <td>{row.inUse ? 'yes' : 'no'}</td>
        </tr>
      ))}
    </tbody>
  </table>
)

/** The suite and floor, each job and its algorithm, what is still accepted until when, and the vendor schemes. */
export const JobTable = ({ report }: JobTableProps): ReactElement => (
  <>
    {facts(report)}
    {jobs(report)}
    {stillAccepted(report)}
    {vendors(report)}
  </>
)
