// Template-level console shell: shared top bar, two views, language and theme
// switching. Dependency-free ES module so the page also works without a bundler
// or Node runtime when served straight from web/.
import { LANGUAGES } from './lib/languages.js'
import { getLang, initLang, mirrorHtml, onLangChange, setLang, t } from './lib/i18n.js'
import { getTheme, initTheme, onThemeChange, toggleTheme } from './lib/theme.js'
import { button, chip, el, svgEl } from './lib/dom.js'
import { readToken } from './lib/api-try.js'
import { describeFailure, networkFailure } from './lib/api-errors.js'
import {
  answerRequest,
  nodeRequest,
  neighborsRequest,
  putNodeRequest,
  reindexRequest,
  schemaRequest,
  searchRequest,
  statsRequest,
} from './lib/api-graph.js'
import { renderStatus } from './views/status.js'
import { loadStatusSnapshot } from './views/status-loader.js'
import { cleanupDocs, renderDocs } from './views/docs.js'
import { initialGraphState, renderGraph } from './views/graph.js'
import { initialBackupState, renderBackup } from './views/backup.js'
import {
  archiveNameFromFile,
  createRequest,
  downloadRequest,
  restoreRequest,
  saveBlob,
  statusRequest,
  uploadRequest,
} from './lib/api-backup.js'

const root = document.getElementById('app')

// Notice fields hold machine-readable descriptors from loadStatusSnapshot;
// the status view localises them on every render, so a language switch does
// not need another fetch to update the wording.
const statusState = {
  health: {},
  build: '',
  decisions: [],
  healthError: null,
  decisionsError: null,
  loaded: false,
}
// `drafts` keeps unsent requests alive across the shell's full re-render; the
// token never enters this state, it stays in sessionStorage.
const docsState = { open: {}, drafts: {} }
// The graph view keeps its selection, filters and probe results across the
// shell's re-renders, exactly like the docs drafts above.
const graphState = initialGraphState()
// Backup keeps its scheduler snapshot, archive list, restore form and report
// across the shell's re-renders, like the graph selection above.
const backupState = initialBackupState()
const VIEWS = ['status', 'docs', 'graph', 'backup']
const initialSearch =
  typeof window !== 'undefined' && window.location ? window.location.search : ''
const initialView = new URLSearchParams(initialSearch).get('view')
let view = VIEWS.includes(initialView) ? initialView : 'status'
let langMenuOpen = false

// The Aria Compute badge shared with agenthub: a rounded-square mark whose two
// inks come from the theme tokens, so it costs no separate image request. It is
// assembled from SVG nodes instead of parsed markup, so the console keeps a
// single rendering path: `textContent` plus `createElement` / `createElementNS`.
function brandMark() {
  const mark = el('span', 'brand-mark')
  const glyph = svgEl('svg', {
    class: 'brand-glyph',
    viewBox: '1 1 62 62',
    width: '28',
    height: '28',
    'aria-hidden': 'true',
    focusable: 'false',
  })
  glyph.appendChild(
    svgEl('rect', { class: 'brand-badge-bg', x: '1', y: '1', width: '62', height: '62', rx: '18' }),
  )
  const inks = svgEl('g', {
    class: 'brand-badge-fg',
    fill: 'none',
    'stroke-linecap': 'round',
    'stroke-linejoin': 'round',
  })
  inks.appendChild(svgEl('path', { d: 'M12 53 23 11', 'stroke-width': '8' }))
  inks.appendChild(svgEl('circle', { cx: '41', cy: '37', r: '11', 'stroke-width': '6' }))
  inks.appendChild(svgEl('path', { d: 'M51 54V27', 'stroke-width': '6' }))
  glyph.appendChild(inks)
  mark.appendChild(glyph)
  return mark
}

function buildLangSwitcher() {
  const wrap = el('div', 'lang')
  const current = LANGUAGES.find(([code]) => code === getLang())?.[1] ?? 'English'
  const trigger = button('', 'icon-btn')
  trigger.setAttribute('aria-label', t('shell', 'langLabel'))
  trigger.title = t('shell', 'langLabel')
  trigger.appendChild(el('span', 'theme-glyph', '◎'))
  trigger.appendChild(el('span', 'label', current))
  trigger.addEventListener('click', () => {
    langMenuOpen = !langMenuOpen
    render()
  })
  wrap.appendChild(trigger)

  if (langMenuOpen) {
    const menu = el('div', 'lang-menu')
    menu.setAttribute('role', 'listbox')
    for (const [code, name] of LANGUAGES) {
      const item = button(name, `lang-item${code === getLang() ? ' active' : ''}`, () => {
        langMenuOpen = false
        setLang(code)
      })
      item.setAttribute('role', 'option')
      item.setAttribute('aria-selected', code === getLang() ? 'true' : 'false')
      menu.appendChild(item)
    }
    wrap.appendChild(menu)
  }
  return wrap
}

function buildThemeButton() {
  const theme = getTheme()
  const toDark = theme === 'light'
  const action = t('shell', toDark ? 'themeToDark' : 'themeToLight')
  const btn = button('', 'icon-btn')
  btn.setAttribute('aria-label', action)
  btn.title = `${t('shell', 'themeLabel')} · ${action}`
  btn.appendChild(el('span', 'theme-glyph', toDark ? '☾' : '☀'))
  btn.appendChild(el('span', 'label', t('shell', toDark ? 'themeDark' : 'themeLight')))
  btn.addEventListener('click', toggleTheme)
  return btn
}

function buildTopbar() {
  const bar = el('header', 'topbar')
  const inner = el('div', 'topbar-inner')

  const brand = el('div', 'brand')
  brand.appendChild(brandMark())
  brand.appendChild(el('span', 'brand-name', 'AgentMem'))
  inner.appendChild(brand)

  const tabs = el('nav', 'tabs')
  for (const [id, key] of [
    ['status', 'navStatus'],
    ['docs', 'navDocs'],
    ['graph', 'navGraph'],
    ['backup', 'navBackup'],
  ]) {
    const label = id === 'graph' ? t('graph', key) : id === 'backup' ? t('backup', key) : t('shell', key)
    const tab = button(label, `tab${view === id ? ' active' : ''}`, () => {
      view = id
      langMenuOpen = false
      render()
      if (id === 'graph' && !graphState.loaded) loadGraph()
      if (id === 'backup' && !backupState.loaded) loadBackups()
    })
    tab.setAttribute('data-focus-key', `tab:${id}`)
    tabs.appendChild(tab)
  }
  inner.appendChild(tabs)

  const actions = el('div', 'topbar-actions')
  if (view === 'status' || view === 'backup') {
    const refresh = button('', 'icon-btn', view === 'status' ? loadStatus : loadBackups)
    refresh.setAttribute('aria-label', t('shell', 'refresh'))
    refresh.title = t('shell', 'refresh')
    refresh.appendChild(el('span', 'theme-glyph', '↻'))
    refresh.appendChild(el('span', 'label', t('shell', 'refresh')))
    actions.appendChild(refresh)
  }
  actions.appendChild(buildLangSwitcher())
  actions.appendChild(buildThemeButton())
  inner.appendChild(actions)

  bar.appendChild(inner)
  return bar
}

function buildPageHead() {
  const head = el('div', 'page-head')
  const row = el('div', 'page-title-row')
  let title = t('api', 'pageTitle')
  let sub = t('api', 'pageSub')
  if (view === 'status') {
    title = t('shell', 'statusHeadTitle')
    sub = t('shell', 'statusHeadSub')
  } else if (view === 'graph') {
    title = t('graph', 'headTitle')
    sub = t('graph', 'headSub')
  } else if (view === 'backup') {
    title = t('backup', 'headTitle')
    sub = t('backup', 'headSub')
  }
  row.appendChild(el('h1', null, title))
  head.appendChild(row)
  head.appendChild(el('p', 'page-sub', sub))
  return head
}

function buildFooter() {
  const theme = getTheme()
  const footer = el('footer', 'footer')
  const inner = el('div', 'footer-inner')
  // The build stamp sits to the left of the subtitle; the footer meta stays
  // pushed to the far end by its own margin.
  if (statusState.build) inner.appendChild(el('span', 'footer-build', statusState.build))
  inner.appendChild(el('span', null, t('shell', 'subtitle')))
  const meta = el('div', 'footer-meta')
  meta.appendChild(el('span', null, t('shell', 'footerSource')))
  meta.appendChild(chip(getLang()))
  meta.appendChild(chip(t('shell', theme === 'light' ? 'themeLight' : 'themeDark')))
  inner.appendChild(meta)
  footer.appendChild(inner)
  return footer
}

function render() {
  const scrollY = window.scrollY
  // The shell rebuilds the whole tree on every action. Remember which control
  // had focus so keyboard users land on the same control after the rebuild.
  const focusKey = document.activeElement?.getAttribute?.('data-focus-key') ?? ''
  cleanupDocs()
  root.replaceChildren()
  root.appendChild(buildTopbar())
  const main = el('main', 'main')
  main.appendChild(buildPageHead())
  const host = el('div', 'view')
  host.id = 'view'
  main.appendChild(host)
  root.appendChild(main)
  root.appendChild(buildFooter())

  if (view === 'status') {
    renderStatus(host, statusState)
  } else if (view === 'graph') {
    renderGraph(host, graphState, graphActions)
  } else if (view === 'backup') {
    renderBackup(host, backupState, backupActions)
  } else {
    renderDocs(host, docsState, {
      onToggle: (key) => {
        docsState.open[key] = !docsState.open[key]
        render()
      },
      onDraft: (key, draft) => {
        docsState.drafts[key] = draft
      },
    })
  }
  window.scrollTo(0, scrollY)
  if (focusKey) {
    for (const node of root.querySelectorAll('[data-focus-key]')) {
      if (node.getAttribute('data-focus-key') === focusKey) {
        node.focus?.({ preventScroll: true })
        break
      }
    }
  }
}

async function loadStatus() {
  // The docs workbench token is reused for the private decisions probe. The
  // loader keeps a 401/403 there from masking the public /healthz result, and
  // it resolves both probes with allSettled, so a failed probe is a field in
  // the snapshot rather than a rejection here.
  Object.assign(statusState, await loadStatusSnapshot(fetch, readToken()))
  if (view === 'status') render()
}

/** One authenticated JSON call against a graph endpoint. */
async function callGraph(request) {
  let response
  try {
    response = await fetch(request.url, request.init)
  } catch (cause) {
    // A transport failure has no status; the sentinel lets the notice explain it.
    throw networkFailure(cause)
  }
  let data = null
  try {
    data = await response.json()
  } catch (error) {
    // A 204 or a proxy error page has no JSON body; the status code still rules.
    data = null
  }
  if (!response.ok) {
    const detail = data && typeof data.error === 'string' ? data.error : `HTTP ${response.status}`
    const failure = new Error(detail)
    failure.status = response.status
    throw failure
  }
  return data
}

function graphFail(err, scope) {
  graphState.failure = describeFailure(err, { scope, token: readToken() })
}

/** Loads the index size, the declared types and the first result page. */
async function loadGraph() {
  graphState.busy = 'load'
  if (view === 'graph') render()
  try {
    const token = readToken()
    const [stats, schema] = await Promise.all([
      callGraph(statsRequest(token)),
      callGraph(schemaRequest(token)),
    ])
    if (!stats || typeof stats !== 'object' || Array.isArray(stats)) {
      throw new Error(t('shell', 'badStatus'))
    }
    graphState.stats = {
      nodes: Number(stats.nodes) || 0,
      edges: Number(stats.edges) || 0,
      stale: Number(stats.stale) || 0,
    }
    const edgeTypes = schema && schema.edge_types ? Object.keys(schema.edge_types) : []
    graphState.types = schema && schema.node_types ? Object.keys(schema.node_types) : []
    graphState.edgeTypes = edgeTypes
    graphState.activeEdgeTypes = graphState.activeEdgeTypes.filter((type) => edgeTypes.includes(type))
    // Opens on the first page so the list is never empty for no reason.
    const hits = await callGraph(
      searchRequest({ query: graphState.query, nodeType: graphState.nodeType }, token),
    )
    graphState.hits = Array.isArray(hits) ? hits : []
    graphState.failure = null
  } catch (err) {
    graphFail(err, 'knowledge:read')
  }
  graphState.busy = ''
  graphState.loaded = true
  if (view === 'graph') render()
}

async function searchGraph() {
  graphState.busy = 'search'
  if (view === 'graph') render()
  try {
    const hits = await callGraph(
      searchRequest({ query: graphState.query, nodeType: graphState.nodeType }, readToken()),
    )
    graphState.hits = Array.isArray(hits) ? hits : []
    graphState.failure = null
  } catch (err) {
    graphState.hits = []
    graphFail(err, 'knowledge:read')
  }
  graphState.busy = ''
  if (view === 'graph') render()
}

async function selectGraphNode(id) {
  if (!id) return
  graphState.busy = 'node'
  if (view === 'graph') render()
  try {
    graphState.selected = await callGraph(nodeRequest(id, readToken()))
    graphState.subgraph = null
    graphState.failure = null
  } catch (err) {
    graphState.selected = null
    graphFail(err, 'knowledge:read')
  }
  graphState.busy = ''
  if (view === 'graph') render()
}

async function expandGraph() {
  if (!graphState.selected) return
  graphState.busy = 'neighbors'
  if (view === 'graph') render()
  try {
    graphState.subgraph = await callGraph(
      neighborsRequest(
        {
          from: graphState.selected.concept_id,
          depth: graphState.depth,
          direction: graphState.direction,
          edgeTypes: graphState.activeEdgeTypes,
        },
        readToken(),
      ),
    )
    graphState.failure = null
  } catch (err) {
    graphState.subgraph = null
    graphFail(err, 'knowledge:read')
  }
  graphState.busy = ''
  if (view === 'graph') render()
}

async function checkAnswerability() {
  const question = graphState.question.trim()
  if (!question) {
    graphState.coverage = null
    if (view === 'graph') render()
    return
  }
  graphState.busy = 'answer'
  if (view === 'graph') render()
  try {
    graphState.coverage = await callGraph(answerRequest(question, readToken()))
    graphState.failure = null
  } catch (err) {
    graphState.coverage = null
    graphFail(err, 'knowledge:read')
  }
  graphState.busy = ''
  if (view === 'graph') render()
}

async function reindexGraph() {
  graphState.busy = 'reindex'
  if (view === 'graph') render()
  try {
    await callGraph(reindexRequest(readToken()))
    graphState.failure = null
  } catch (err) {
    graphFail(err, 'migrate:run')
  }
  graphState.busy = ''
  await loadGraph()
}

async function saveGraphNode() {
  if (!graphState.draft.id) return
  graphState.busy = 'save'
  if (view === 'graph') render()
  try {
    graphState.saved = await callGraph(putNodeRequest(graphState.draft, readToken()))
    graphState.failure = null
    graphState.busy = ''
    await searchGraph()
    await selectGraphNode(graphState.saved.concept_id)
    return
  } catch (err) {
    graphState.saved = null
    graphFail(err, 'graph:write')
  }
  graphState.busy = ''
  if (view === 'graph') render()
}

// Mutating the state without re-rendering keeps focus inside a field that the
// operator is still typing in; every fetch below re-renders on completion.
const graphActions = {
  onQuery: (value) => {
    graphState.query = value
  },
  onQuestion: (value) => {
    graphState.question = value
  },
  onType: (value) => {
    graphState.nodeType = value
    searchGraph()
  },
  onDepth: (value) => {
    graphState.depth = value
    if (graphState.subgraph) expandGraph()
    else if (view === 'graph') render()
  },
  onDirection: (value) => {
    graphState.direction = value
    if (graphState.subgraph) expandGraph()
    else if (view === 'graph') render()
  },
  onEdgeType: (type) => {
    const active = graphState.activeEdgeTypes
    graphState.activeEdgeTypes = active.includes(type)
      ? active.filter((item) => item !== type)
      : [...active, type]
    if (graphState.subgraph) expandGraph()
    else if (view === 'graph') render()
  },
  onSearch: searchGraph,
  onSelect: selectGraphNode,
  onExpand: expandGraph,
  onAnswer: checkAnswerability,
  onReindex: reindexGraph,
  onRetry: loadGraph,
  onDraft: (field, value) => {
    graphState.draft[field] = value
  },
  onSave: saveGraphNode,
  onOpenDocs: () => {
    view = 'docs'
    render()
  },
}

/** One authenticated JSON call against a backup endpoint. */
async function callBackup(request) {
  let response
  try {
    response = await fetch(request.url, request.init)
  } catch (cause) {
    throw networkFailure(cause)
  }
  let data = null
  try {
    data = await response.json()
  } catch (error) {
    data = null
  }
  if (!response.ok) {
    const detail = data && typeof data.error === 'string' ? data.error : `HTTP ${response.status}`
    const failure = new Error(detail)
    failure.status = response.status
    throw failure
  }
  return data
}

function backupFail(err, scope) {
  backupState.failure = describeFailure(err, { scope, token: readToken() })
}

/** Reads the scheduler snapshot and the archive list in one request. */
async function loadBackups() {
  backupState.busy = 'load'
  if (view === 'backup') render()
  try {
    const data = await callBackup(statusRequest(readToken()))
    if (!data || typeof data !== 'object' || Array.isArray(data)) {
      throw new Error(t('shell', 'badStatus'))
    }
    backupState.status = data.status && typeof data.status === 'object' ? data.status : {}
    backupState.archives = Array.isArray(data.archives) ? data.archives : []
    backupState.failure = null
  } catch (err) {
    backupFail(err, 'audit:read')
  }
  backupState.busy = ''
  backupState.loaded = true
  if (view === 'backup') render()
}

async function createBackup() {
  backupState.busy = 'create'
  if (view === 'backup') render()
  try {
    await callBackup(createRequest(readToken()))
    backupState.failure = null
  } catch (err) {
    backupFail(err, 'migrate:run')
  }
  backupState.busy = ''
  await loadBackups()
}

async function uploadArchive() {
  const { uploadFile, uploadName } = backupState
  if (!uploadFile || !uploadName) return
  backupState.busy = 'upload'
  if (view === 'backup') render()
  try {
    await callBackup(uploadRequest(uploadName, uploadFile, readToken()))
    backupState.uploadFile = null
    backupState.uploadName = ''
    backupState.failure = null
  } catch (err) {
    backupFail(err, 'migrate:run')
  }
  backupState.busy = ''
  await loadBackups()
}

async function downloadArchive(name) {
  if (!name) return
  backupState.busy = 'download'
  if (view === 'backup') render()
  try {
    const request = downloadRequest(name, readToken())
    let response
    try {
      response = await fetch(request.url, request.init)
    } catch (cause) {
      throw networkFailure(cause)
    }
    if (!response.ok) {
      let detail = `HTTP ${response.status}`
      try {
        const data = await response.json()
        if (data && typeof data.error === 'string') detail = data.error
      } catch (error) {
        // A binary error page still answers with the status code.
      }
      const failure = new Error(detail)
      failure.status = response.status
      throw failure
    }
    const blob = await response.blob()
    if (!saveBlob(blob, name)) throw new Error(t('shell', 'badStatus'))
    backupState.failure = null
  } catch (err) {
    backupFail(err, 'audit:read')
  }
  backupState.busy = ''
  if (view === 'backup') render()
}

async function restoreBackup(name) {
  backupState.form.name = name
  backupState.busy = 'restore'
  if (view === 'backup') render()
  try {
    backupState.report = await callBackup(restoreRequest({ ...backupState.form, name }, readToken()))
    backupState.failure = null
  } catch (err) {
    backupState.report = null
    backupFail(err, 'migrate:run')
  }
  backupState.busy = ''
  if (view === 'backup') render()
}

const backupActions = {
  onRetry: loadBackups,
  onCreate: createBackup,
  onPick: (file) => {
    backupState.uploadFile = file || null
    backupState.uploadName = archiveNameFromFile(file && file.name ? file.name : '')
  },
  onUploadName: (value) => {
    backupState.uploadName = value
  },
  onUpload: uploadArchive,
  onDownload: downloadArchive,
  onForm: (field, value) => {
    backupState.form[field] = value
  },
  onRestore: restoreBackup,
  onOpenDocs: () => {
    view = 'docs'
    render()
  },
}

initTheme()
initLang()
onLangChange(() => render())
onThemeChange(() => render())
render()
loadStatus()
if (view === 'graph') loadGraph()
if (view === 'backup') loadBackups()
