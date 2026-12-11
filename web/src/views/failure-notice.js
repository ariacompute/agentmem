// Failure guidance shared by the graph and backup views.
//
// A failed load is not just a message: the notice names the cause, lists the
// ordered steps that fix it, shows the scope the call needed and the server's
// own detail verbatim, and (for auth failures) offers the token field and a
// shortcut to the API docs. The token only ever moves through readToken() /
// storeToken(); it never enters the view state.
import { button, el } from '../lib/dom.js'
import { t } from '../lib/i18n.js'
import { readToken, storeToken } from '../lib/api-try.js'

/** Copy for codes that read the same on both pages. */
const CODE_COPY = {
  auth: {
    ns: 'notice',
    title: 'authTitle',
    body: 'authBody',
    steps: ['authStep1', 'authStep2', 'authStep3', 'authStep4'],
  },
  forbidden: {
    ns: 'notice',
    title: 'forbiddenTitle',
    body: 'forbiddenBody',
    steps: ['forbiddenStep1', 'authStep3', 'authStep4'],
  },
  rate: { ns: 'notice', title: 'rateTitle', body: 'rateBody', steps: ['rateStep1'] },
  server: { ns: 'notice', title: 'serverTitle', body: 'serverBody', steps: ['serverStep1'] },
  network: { ns: 'notice', title: 'networkTitle', body: 'networkBody', steps: ['networkStep1'] },
  unknown: { ns: 'notice', title: 'unknownTitle', body: 'unknownBody', steps: ['unknownStep1'] },
}

/** Codes whose wording is page-specific (a 404 means two different things). */
const PAGE_COPY = {
  graph: {
    missing: {
      ns: 'graph',
      title: 'missingTitle',
      body: 'missingBody',
      steps: ['missingStep1', 'missingStep2'],
    },
    rejected: { ns: 'notice', title: 'serverTitle', body: 'serverBody', steps: ['serverStep1'] },
  },
  backup: {
    missing: { ns: 'backup', title: 'goneTitle', body: 'goneBody', steps: ['goneStep1'] },
    rejected: {
      ns: 'backup',
      title: 'unavailableTitle',
      body: 'unavailableBody',
      steps: ['unavailableStep1', 'unavailableStep2'],
    },
  },
}

function copyFor(code, page) {
  const overrides = PAGE_COPY[page]
  const override = overrides ? overrides[code] : undefined
  return override || CODE_COPY[code] || CODE_COPY.unknown
}

/** True when the notice offers the token field and the docs shortcut. */
function wantsToken(code) {
  return code === 'auth' || code === 'forbidden'
}

/**
 * Builds the notice for one described failure.
 *
 * `page` selects the page-specific wording; `actions` supplies `onRetry` and
 * `onOpenDocs`. Returns the node so the caller decides where it goes.
 */
export function buildFailureNotice(failure, actions, page = 'graph') {
  const copy = copyFor(failure.code, page)
  const wrap = el('div', 'notice failure')
  wrap.setAttribute('role', 'alert')

  const title = el('p', 'failure-title')
  title.appendChild(el('strong', null, t(copy.ns, copy.title)))
  wrap.appendChild(title)
  wrap.appendChild(el('p', 'failure-body', t(copy.ns, copy.body)))

  if (failure.code === 'auth') {
    const state = failure.hasToken ? 'tokenStored' : 'tokenMissing'
    wrap.appendChild(el('p', 'failure-token-state', t('notice', state)))
  }

  const tokenCodes = wantsToken(failure.code)
  if (tokenCodes && failure.scope) {
    const scope = el('p', 'failure-scope')
    scope.appendChild(el('span', null, `${t('notice', 'scopeLabel')}: `))
    scope.appendChild(el('code', 'mono', failure.scope))
    wrap.appendChild(scope)
  }

  wrap.appendChild(el('p', 'failure-steps-title', t('notice', 'stepsTitle')))
  const steps = el('ol', 'failure-steps')
  for (const key of copy.steps) steps.appendChild(el('li', null, t(copy.ns, key)))
  wrap.appendChild(steps)

  if (failure.detail) {
    const detail = el('p', 'failure-detail mono')
    detail.appendChild(el('span', null, `${t('notice', 'detailLabel')}: `))
    detail.appendChild(el('span', null, failure.detail))
    wrap.appendChild(detail)
  }

  if (tokenCodes) {
    const row = el('div', 'failure-token')
    const input = document.createElement('input')
    input.type = 'password'
    input.className = 'input mono'
    input.autocomplete = 'off'
    input.spellcheck = false
    input.setAttribute('aria-label', t('notice', 'tokenLabel'))
    input.placeholder = t('notice', 'tokenLabel')
    input.value = readToken()
    row.appendChild(input)
    row.appendChild(
      button(t('notice', 'tokenSave'), 'btn', () => {
        storeToken(input.value)
        actions.onRetry()
      }),
    )
    wrap.appendChild(row)
  }

  const bar = el('div', 'failure-actions')
  bar.appendChild(button(t('notice', 'retry'), 'btn compact', actions.onRetry))
  if (tokenCodes) {
    bar.appendChild(button(t('notice', 'openDocs'), 'btn btn-ghost compact', actions.onOpenDocs))
  }
  wrap.appendChild(bar)

  return wrap
}
