import { checked } from './fixtures.js'
import type { Checked } from '../validate.js'
import type * as T from '../types.js'

export type {
  PeopleDocument,
  DesiredUploadRequest,
  TrustedRootUploadRequest,
  PeopleUploadRequest,
  RollbackRequest,
  ViewLink,
  PullRequest,
  RunLogRead,
  RunLog,
  EnrolRequest,
  ConfigUploadRequest,
  LocationRequest,
  LocationEnvironment,
  LocationUploadRequest,
} from '../types.js'

/** The people document and the runtime road (C11): the routes that carry desired state, roots, people, rollback, pull and the run log. */

/** Checks a people document (the names of one environment's reach) as a writer. */
export function checkPeopleDocument(value: unknown): Checked<T.PeopleDocument> {
  return checked<T.PeopleDocument>('people-document', 'writer', value)
}

/** Reads a people document as a consumer. */
export function readPeopleDocument(value: unknown): Checked<T.PeopleDocument> {
  return checked<T.PeopleDocument>('people-document', 'reader', value)
}

/** Checks the parts of a desired-state upload the connector reads before the body, as a writer. */
export function checkDesiredUpload(value: unknown): Checked<T.DesiredUploadRequest> {
  return checked<T.DesiredUploadRequest>('desired-upload', 'writer', value)
}

/** Checks the parts of a trusted-root upload the connector reads before the body, as a writer. */
export function checkTrustedRootUpload(value: unknown): Checked<T.TrustedRootUploadRequest> {
  return checked<T.TrustedRootUploadRequest>('trusted-root-upload', 'writer', value)
}

/** Checks the parts of a people-document upload the connector reads before the body, as a writer. */
export function checkPeopleUpload(value: unknown): Checked<T.PeopleUploadRequest> {
  return checked<T.PeopleUploadRequest>('people-upload', 'writer', value)
}

/** Checks a rollback request as a writer. */
export function checkRollbackRequest(value: unknown): Checked<T.RollbackRequest> {
  return checked<T.RollbackRequest>('rollback-request', 'writer', value)
}

/** Reads a rollback request as a consumer. */
export function readRollbackRequest(value: unknown): Checked<T.RollbackRequest> {
  return checked<T.RollbackRequest>('rollback-request', 'reader', value)
}

/** Checks a viewing link as a writer. */
export function checkViewLink(value: unknown): Checked<T.ViewLink> {
  return checked<T.ViewLink>('view-link', 'writer', value)
}

/** Reads a viewing link as a consumer. */
export function readViewLink(value: unknown): Checked<T.ViewLink> {
  return checked<T.ViewLink>('view-link', 'reader', value)
}

/** Checks a pull request as a writer. */
export function checkPullRequest(value: unknown): Checked<T.PullRequest> {
  return checked<T.PullRequest>('pull-request', 'writer', value)
}

/** Reads a pull request as a consumer. */
export function readPullRequest(value: unknown): Checked<T.PullRequest> {
  return checked<T.PullRequest>('pull-request', 'reader', value)
}

/** Checks a signed run log read as a writer. */
export function checkRunLogRead(value: unknown): Checked<T.RunLogRead> {
  return checked<T.RunLogRead>('run-log-read', 'writer', value)
}

/** Reads a signed run log read as a consumer. */
export function readRunLogRead(value: unknown): Checked<T.RunLogRead> {
  return checked<T.RunLogRead>('run-log-read', 'reader', value)
}

/** Checks a run log answer as a writer. */
export function checkRunLog(value: unknown): Checked<T.RunLog> {
  return checked<T.RunLog>('run-log', 'writer', value)
}

/** Reads a run log answer as a consumer. */
export function readRunLog(value: unknown): Checked<T.RunLog> {
  return checked<T.RunLog>('run-log', 'reader', value)
}

/** Checks an enrol request, with its optional server origin and name, as a writer. */
export function checkEnrolRequest(value: unknown): Checked<T.EnrolRequest> {
  return checked<T.EnrolRequest>('enrol-request', 'writer', value)
}

/** Reads an enrol request as a consumer. */
export function readEnrolRequest(value: unknown): Checked<T.EnrolRequest> {
  return checked<T.EnrolRequest>('enrol-request', 'reader', value)
}

/** Checks the parts of a config version upload the connector reads before the body, as a writer. */
export function checkConfigUpload(value: unknown): Checked<T.ConfigUploadRequest> {
  return checked<T.ConfigUploadRequest>('config-upload', 'writer', value)
}

/** Checks a signed location request as a writer: places only, never key material. */
export function checkLocationRequest(value: unknown): Checked<T.LocationRequest> {
  return checked<T.LocationRequest>('location-request', 'writer', value)
}

/** Reads a signed location request as a consumer; a field named like key material is still refused. */
export function readLocationRequest(value: unknown): Checked<T.LocationRequest> {
  return checked<T.LocationRequest>('location-request', 'reader', value)
}

/** Checks the parts of a location gate call the connector reads before the body, as a writer. */
export function checkLocationUpload(value: unknown): Checked<T.LocationUploadRequest> {
  return checked<T.LocationUploadRequest>('location-upload', 'writer', value)
}
