// Status snapshot loader. The two probes are independent: /healthz defines
// service health and is public, while /v1/decisions needs a bearer token.
// Both receive the same token when one is present so the health snapshot can
// include the exact build commit; a missing or rejected token must not turn a
// healthy service into a failed card.
import { t } from '../lib/i18n.js'

const HEALTH_PATH = '/healthz'
const DECISIONS_PATH = '/v1/decisions?limit=20'
const TOKEN_STATUSES = new Set([401, 403])

async function readJson(fetchImpl, path, init) {
  const response = await fetchImpl(path, init)
  if (!response.ok) {
    const error = new Error(t('shell', 'badStatus'))
    error.status = response.status
    throw error
  }
  return (await response.json()) || {}
}

function messageOf(reason) {
  return t('shell', 'apiError') + (reason && reason.message ? reason.message : '')
}

// The server stamps the release tag and revision at build time. This is
// machine data, not prose: trimming the revision here keeps the footer compact
// even when a caller passes a full hash. dev/unknown are the loader's fallback
// sentinels, so a build without a real stamp must render no footer line at all.
const STAMP_SENTINELS = new Set(['dev', 'unknown'])

function buildLabel(health) {
  const version = String(health?.version ?? '')
  const commit = String(health?.commit ?? '').slice(0, 7)
  if (STAMP_SENTINELS.has(version)) return ''
  if (!commit || STAMP_SENTINELS.has(commit)) return version
  return `${version}@${commit}`
}

/**
 * Reads health and recent decisions with allSettled so one failure cannot hide
 * the other result. The returned strings are already localised; the caller
 * only decides which card displays them. The build label is derived from the
 * public health snapshot so it appears on every view, not just Status.
 */
export async function loadStatusSnapshot(fetchImpl = globalThis.fetch, token = '') {
  const authorized = token ? { headers: { Authorization: `Bearer ${token}` } } : undefined
  const [healthResult, decisionsResult] = await Promise.allSettled([
    readJson(fetchImpl, HEALTH_PATH, authorized),
    readJson(fetchImpl, DECISIONS_PATH, authorized),
  ])

  const health = healthResult.status === 'fulfilled' ? healthResult.value : {}
  const decisions =
    decisionsResult.status === 'fulfilled' && Array.isArray(decisionsResult.value)
      ? decisionsResult.value
      : []

  const healthError = healthResult.status === 'rejected' ? messageOf(healthResult.reason) : ''
  let decisionsError = ''
  if (decisionsResult.status === 'rejected') {
    const reason = decisionsResult.reason
    decisionsError = TOKEN_STATUSES.has(reason && reason.status)
      ? t('shell', 'decisionsAuth')
      : messageOf(reason)
  }

  return {
    health,
    decisions,
    build: buildLabel(health),
    healthError,
    decisionsError,
    loaded: true,
  }
}
