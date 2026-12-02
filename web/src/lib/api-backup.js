// Request shaping and derived facts for the backup console view.
//
// Pure functions only: no DOM, no network. The view renders and the shell owns
// the fetch call. The invariant this module enforces matches the graph module:
// a bearer token only ever travels in the Authorization header, never in a URL.

/** Canonical archive name, mirrored from internal/backup/format.go. */
export const ARCHIVE_RE = /^agentmem-backup-[0-9]{8}T[0-9]{9}Z\.tar\.gz$/

/** Restore strategies offered by the console. `auto` is the server default. */
export const MODES = ['auto', 'exact', 'merge']

/** Merge conflict policies; `archive` wins by default. */
export const CONFLICTS = ['archive', 'skip', 'fail']

function blank(value) {
  return value === undefined || value === null || String(value).trim() === ''
}

/** Fetch init shared by every backup call; the token only rides the header. */
export function backupInit(method, token, { body, contentType } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  const init = { method, headers, credentials: 'omit', cache: 'no-store', redirect: 'error' }
  if (body !== undefined) {
    headers['Content-Type'] = contentType || 'application/json'
    init.body = body
  }
  return init
}

export function statusRequest(token) {
  return { url: '/v1/backup', init: backupInit('GET', token) }
}

export function createRequest(token) {
  return { url: '/v1/backup', init: backupInit('POST', token, { body: '{}' }) }
}

export function downloadRequest(name, token) {
  return {
    url: `/v1/backup/archive?name=${encodeURIComponent(String(name || ''))}`,
    init: backupInit('GET', token),
  }
}

/**
 * Raw gzip upload. The caller validates the name first (`isArchiveName`); this
 * builder refuses a non-canonical name instead of letting the server 400.
 */
export function uploadRequest(name, file, token) {
  if (!isArchiveName(name)) throw new Error('invalid archive name')
  if (!file) throw new Error('no file selected')
  return {
    url: `/v1/backup/archive?name=${encodeURIComponent(name)}`,
    init: backupInit('PUT', token, { body: file, contentType: 'application/gzip' }),
  }
}

export function restoreRequest(
  { name, mode = 'auto', conflict = 'archive', dryRun = false, force = false } = {},
  token,
) {
  const body = JSON.stringify({
    name: String(name || ''),
    mode: blank(mode) ? 'auto' : String(mode),
    conflict: blank(conflict) ? 'archive' : String(conflict),
    dry_run: Boolean(dryRun),
    force: Boolean(force),
  })
  return { url: '/v1/backup/restore', init: backupInit('POST', token, { body }) }
}

/** Reports whether a string is a canonical archive name. */
export function isArchiveName(name) {
  return ARCHIVE_RE.test(String(name || ''))
}

/** Uses the picked file name when it is already canonical; else empty. */
export function archiveNameFromFile(fileName) {
  const name = String(fileName || '').trim()
  return isArchiveName(name) ? name : ''
}

const BYTE_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB']

/** Human-readable byte count; binary units keep the numbers small. */
export function formatBytes(value) {
  const bytes = Number(value)
  if (!Number.isFinite(bytes) || bytes < 0) return '-'
  if (bytes < 1024) return `${Math.round(bytes)} B`
  let amount = bytes
  let unit = 0
  while (amount >= 1024 && unit < BYTE_UNITS.length - 1) {
    amount /= 1024
    unit += 1
  }
  return `${amount.toFixed(amount >= 10 ? 0 : 1)} ${BYTE_UNITS[unit]}`
}

/** Formats a server RFC 3339 timestamp as `YYYY-MM-DD HH:MM:SS`. */
export function formatStamp(value) {
  if (blank(value)) return '-'
  const text = String(value)
  const match = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}:\d{2})/.exec(text)
  return match ? `${match[1]} ${match[2]}` : text
}

/** Formats the scheduler interval in milliseconds as a compact duration. */
export function formatInterval(value) {
  const ms = Number(value)
  if (!Number.isFinite(ms) || ms <= 0) return '-'
  if (ms % 3600000 === 0) return `${ms / 3600000}h`
  if (ms % 60000 === 0) return `${ms / 60000}m`
  return `${Math.round(ms / 1000)}s`
}

/** How many concept bodies the archive holds, or 0 for a malformed record. */
export function bodyCount(record) {
  const counts = record && record.counts
  const bodies = counts ? Number(counts.bodies) : 0
  return Number.isFinite(bodies) && bodies > 0 ? bodies : 0
}

/**
 * Saves a downloaded blob through a temporary anchor.
 *
 * Token never reaches the URL: the blob was already fetched with the header.
 * Returns false when the environment cannot create an object URL, so the shell
 * can surface a normal error instead of throwing.
 */
export function saveBlob(blob, name, doc, urlApi) {
  const documentRef = doc || (typeof document !== 'undefined' ? document : null)
  const urlRef = urlApi || (typeof URL !== 'undefined' ? URL : null)
  if (!blob || !documentRef || !urlRef || typeof urlRef.createObjectURL !== 'function') return false
  const href = urlRef.createObjectURL(blob)
  const anchor = documentRef.createElement('a')
  anchor.href = href
  anchor.download = String(name || 'download')
  anchor.rel = 'noopener'
  if (typeof anchor.click === 'function') anchor.click()
  if (typeof urlRef.revokeObjectURL === 'function') urlRef.revokeObjectURL(href)
  return true
}
