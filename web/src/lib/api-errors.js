// Failure classification for the console views.
//
// Pure functions only: the shell owns fetch and the views render the guidance.
// A failure is described by the HTTP status the caller saw (0 when the request
// never reached the server) plus the raw server detail, which is machine data
// and always rendered verbatim.

/** Codes the notice component knows how to explain. */
export const FAILURE_CODES = [
  'network',
  'auth',
  'forbidden',
  'missing',
  'rejected',
  'rate',
  'server',
  'unknown',
]

/** Statuses the API uses for a refused but well-understood request. */
const REJECTED_STATUSES = new Set([400, 409, 413, 415, 422])

/**
 * Maps an HTTP status onto a failure code.
 *
 * `0` is the sentinel for "the request never reached the server". A 2xx status
 * still counts as a server failure here: the call succeeded at the transport
 * level but the response body was not usable.
 */
export function classifyStatus(status) {
  if (status === 0) return 'network'
  if (status === 401) return 'auth'
  if (status === 403) return 'forbidden'
  if (status === 404) return 'missing'
  if (REJECTED_STATUSES.has(status)) return 'rejected'
  if (status === 429) return 'rate'
  if (status >= 500) return 'server'
  if (status >= 200 && status < 300) return 'server'
  return 'unknown'
}

/** Wraps a `fetch` rejection so it is classifiable as a network failure. */
export function networkFailure(cause) {
  const message = cause && cause.message ? String(cause.message) : 'network error'
  const error = new Error(message)
  error.status = 0
  return error
}

/**
 * Turns a thrown error into the object the notice renders.
 *
 * `detail` is the error message verbatim (a stable server machine string, or
 * `HTTP <status>` when the body had none). `scope` is the permission the failed
 * call needed, supplied by the caller because only it knows the route.
 */
export function describeFailure(err, { scope = '', token = '' } = {}) {
  const status = err && typeof err.status === 'number' ? err.status : undefined
  const detail = err && err.message ? String(err.message) : ''
  return {
    code: classifyStatus(status),
    status: status === undefined ? null : status,
    detail,
    scope: scope || '',
    hasToken: Boolean(token),
  }
}
