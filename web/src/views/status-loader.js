// Status snapshot loader. The two probes are independent: /healthz defines
// service health and is public, while /v1/decisions needs a bearer token.
// Both receive the same token when one is present so the health snapshot can
// include the exact build commit; a missing or rejected token must not turn a
// healthy service into a failed card.
//
// Notices are machine-readable descriptors, never prose: the status view
// localises them at render time so a language switch re-renders the same error
// in the new language without another fetch. The raw server detail stays
// verbatim; only the copy keys are resolved by the view.
const HEALTH_PATH = '/healthz'
const DECISIONS_PATH = '/v1/decisions?limit=20'
const TOKEN_STATUSES = new Set([401, 403])

async function readJson(fetchImpl, path, init) {
  const response = await fetchImpl(path, init)
  if (!response.ok) {
    const error = new Error('badStatus')
    error.code = 'badStatus'
    error.status = response.status
    throw error
  }
  return (await response.json()) || {}
}

/**
 * Describes a rejected probe without localising it. `authStatuses` marks the
 * decisions probe, where 401/403 means "needs a bearer token" rather than a
 * generic API failure.
 */
function noticeOf(reason, authStatuses = false) {
  if (!reason) return null
  if (authStatuses && TOKEN_STATUSES.has(reason.status)) return { code: 'auth' }
  if (reason.code === 'badStatus') return { code: 'badStatus' }
  return { code: 'api', detail: String(reason.message || '') }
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
 * the other result. The returned notices are machine-readable descriptors; the
 * caller decides which card displays them and the view localises them. The
 * build label is derived from the public health snapshot so it appears on
 * every view, not just Status.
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

  return {
    health,
    decisions,
    build: buildLabel(health),
    healthError: noticeOf(healthResult.status === 'rejected' ? healthResult.reason : null),
    decisionsError: noticeOf(
      decisionsResult.status === 'rejected' ? decisionsResult.reason : null,
      true,
    ),
    loaded: true,
  }
}
