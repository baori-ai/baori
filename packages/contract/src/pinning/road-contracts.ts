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
} from '../types.js'

/** The people document and the runtime road (C11): the routes that carry desired state, roots, people and rollback. */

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
