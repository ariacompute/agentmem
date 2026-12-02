// Backup view: scheduler state, the archive list, a manual run, a raw upload
// and the restore form plus its report.
//
// Machine data (archive names, modes, policies, statuses and counts) renders
// verbatim; only labels come from the backup copy namespace. The view never
// touches the token: the shell reads it and passes it in the request header.
import { button, el, kvRow, section } from '../lib/dom.js'
import { t } from '../lib/i18n.js'
import {
  CONFLICTS,
  MODES,
  bodyCount,
  formatBytes,
  formatInterval,
  formatStamp,
  isArchiveName,
} from '../lib/api-backup.js'

function localized(key) {
  return t('backup', key)
}

function badge(text, kind = '') {
  return el('span', `chip ${kind}`.trim(), text)
}

/** Accessible table with a named caption and per-cell column labels. */
function table(host, captionId, caption, columns, rows, emptyText) {
  const wrap = el('div', 'table-wrap')
  wrap.setAttribute('tabindex', '0')
  wrap.setAttribute('role', 'region')
  wrap.setAttribute('aria-labelledby', captionId)
  const node = el('table', 'data-table')
  const cap = el('caption', 'mono', caption)
  cap.id = captionId
  node.appendChild(cap)
  const head = el('thead')
  const headRow = el('tr')
  for (const column of columns) {
    const th = el('th', 'mono', column)
    th.scope = 'col'
    headRow.appendChild(th)
  }
  head.appendChild(headRow)
  node.appendChild(head)
  const body = el('tbody')
  if (rows.length === 0) {
    const tr = el('tr')
    const td = el('td', 'empty', emptyText)
    td.colSpan = columns.length
    tr.appendChild(td)
    body.appendChild(tr)
  }
  for (const cells of rows) {
    const tr = el('tr')
    cells.forEach((cell, index) => {
      const td = el('td')
      td.dataset.label = columns[index]
      if (cell && cell.node) td.appendChild(cell.node)
      else td.textContent = cell === undefined || cell === null ? '-' : String(cell)
      tr.appendChild(td)
    })
    body.appendChild(tr)
  }
  node.appendChild(body)
  wrap.appendChild(node)
  host.appendChild(wrap)
  return wrap
}

function lastRun(status) {
  if (!status || !status.last) return localized('never')
  const last = status.last
  return `${formatStamp(last.at)} · ${last.status} · ${formatBytes(last.bytes)}`
}

function buildStatusCard(state) {
  const card = section(localized('statusTitle'))
  const status = state.status || {}
  const head = el('div', 'detail-head')
  head.appendChild(
    badge(status.scheduled ? localized('scheduledOn') : localized('scheduledOff'), status.scheduled ? '' : 'muted'),
  )
  head.appendChild(badge(status.running ? localized('runningLabel') : localized('idleLabel'), status.running ? 'warn' : 'muted'))
  card.appendChild(head)

  const grid = el('div', 'kv-grid')
  grid.appendChild(kvRow(localized('intervalLabel'), formatInterval(status.interval_ms), true))
  grid.appendChild(kvRow(localized('keepLabel'), status.keep === undefined ? '-' : String(status.keep), true))
  grid.appendChild(kvRow(localized('lastLabel'), lastRun(status), true))
  grid.appendChild(kvRow(localized('maxUploadLabel'), formatBytes(status.max_upload_bytes), true))
  card.appendChild(grid)
  return card
}

function buildArchivesCard(state, actions) {
  const card = section(`${localized('archivesTitle')} · ${state.archives.length}`)
  const downloading = state.busy === 'download'
  table(
    card,
    'backup-archives-caption',
    localized('archivesTitle'),
    [localized('nameCol'), localized('createdCol'), localized('sizeCol'), localized('bodiesCol'), ''],
    state.archives.map((record) => [
      { node: el('span', 'mono', record.name) },
      { node: el('span', 'mono dim', formatStamp(record.created_at)) },
      { node: el('span', 'mono', formatBytes(record.size_bytes)) },
      { node: el('span', 'mono', String(bodyCount(record))) },
      {
        node: (() => {
          const btn = button(
            downloading ? localized('downloadingAction') : localized('downloadAction'),
            'btn btn-ghost compact',
            () => actions.onDownload(record.name),
          )
          btn.disabled = downloading
          return btn
        })(),
      },
    ]),
    localized('noArchives'),
  )
  return card
}

function buildActionsCard(state, actions) {
  const card = section(localized('actionsTitle'))

  const createRow = el('div', 'backup-bar')
  const create = button(
    state.busy === 'create' ? localized('creatingAction') : localized('createAction'),
    'btn',
    actions.onCreate,
  )
  create.disabled = state.busy !== ''
  createRow.appendChild(create)
  card.appendChild(createRow)

  const upload = el('div', 'sub-block')
  upload.appendChild(el('h3', 'sub-title', localized('uploadTitle')))

  const form = el('div', 'backup-bar')
  const fileLabel = el('label', 'detail-label', localized('uploadFileLabel'))
  const fileInput = document.createElement('input')
  fileInput.type = 'file'
  fileInput.className = 'input backup-file'
  fileInput.accept = '.tar.gz,application/gzip'
  fileInput.addEventListener('change', () => {
    const file = fileInput.files && fileInput.files[0] ? fileInput.files[0] : null
    actions.onPick(file)
    if (state.uploadName) nameInput.value = state.uploadName
  })
  fileLabel.appendChild(fileInput)
  form.appendChild(fileLabel)

  const nameLabel = el('label', 'detail-label', localized('uploadNameLabel'))
  const nameInput = document.createElement('input')
  nameInput.type = 'text'
  nameInput.className = 'input mono'
  nameInput.value = state.uploadName
  nameInput.placeholder = 'agentmem-backup-YYYYMMDDTHHMMSSmmmZ.tar.gz'
  nameInput.spellcheck = false
  nameInput.addEventListener('input', () => actions.onUploadName(nameInput.value))
  nameLabel.appendChild(nameInput)
  form.appendChild(nameLabel)

  const uploadBtn = button(
    state.busy === 'upload' ? localized('uploadingAction') : localized('uploadAction'),
    'btn',
    actions.onUpload,
  )
  uploadBtn.disabled = state.busy !== '' || !state.uploadFile || !isArchiveName(state.uploadName)
  form.appendChild(uploadBtn)
  upload.appendChild(form)
  upload.appendChild(el('p', 'note', localized('uploadNameHint')))
  card.appendChild(upload)
  return card
}

function selector(labelText, values, current, onChange) {
  const label = el('label', 'detail-label', labelText)
  const select = el('select', 'input mono')
  for (const value of values) {
    const option = el('option', null, value)
    option.value = value
    if (value === current) option.selected = true
    select.appendChild(option)
  }
  select.addEventListener('change', () => onChange(select.value))
  label.appendChild(select)
  return { label, select }
}

function buildRestoreCard(state, actions) {
  const card = section(localized('restoreTitle'))
  const form = el('div', 'backup-bar')

  const names = state.archives.map((record) => record.name)
  const selected = names.includes(state.form.name) ? state.form.name : names[0] || ''

  const archive = selector(localized('archiveLabel'), names.length > 0 ? names : ['-'], selected, (value) =>
    actions.onForm('name', value),
  )
  if (names.length === 0) archive.select.disabled = true
  form.appendChild(archive.label)

  form.appendChild(selector(localized('modeLabel'), MODES, state.form.mode, (value) => actions.onForm('mode', value)).label)
  form.appendChild(
    selector(localized('conflictLabel'), CONFLICTS, state.form.conflict, (value) =>
      actions.onForm('conflict', value),
    ).label,
  )
  card.appendChild(form)

  const checks = el('div', 'backup-bar')
  for (const [field, key] of [
    ['dryRun', 'dryRunLabel'],
    ['force', 'forceLabel'],
  ]) {
    const label = el('label', 'backup-check')
    const box = document.createElement('input')
    box.type = 'checkbox'
    box.checked = Boolean(state.form[field])
    box.addEventListener('change', () => actions.onForm(field, box.checked))
    label.appendChild(box)
    label.appendChild(el('span', null, localized(key)))
    checks.appendChild(label)
  }

  const restore = button(
    state.busy === 'restore' ? localized('restoringAction') : localized('restoreAction'),
    'btn',
    () => {
      const name = archive.select.value
      if (!name || name === '-') return
      if (window.confirm(localized('restoreConfirm'))) actions.onRestore(name)
    },
  )
  restore.disabled = state.busy !== '' || names.length === 0
  checks.appendChild(restore)
  card.appendChild(checks)
  return card
}

function buildReportCard(state) {
  const card = section(localized('reportTitle'))
  if (!state.report) {
    card.appendChild(el('p', 'empty', localized('noActions')))
    return card
  }
  const report = state.report
  const head = el('div', 'detail-head')
  head.appendChild(badge(String(report.mode || '-')))
  head.appendChild(badge(report.dry_run ? 'dry_run' : 'apply', report.dry_run ? 'muted' : ''))
  if (report.reindex_required) head.appendChild(badge(localized('reindexRequired'), 'warn'))
  card.appendChild(head)

  const grid = el('div', 'kv-grid')
  grid.appendChild(kvRow(localized('appliedLabel'), String(report.applied ?? 0), true))
  grid.appendChild(kvRow(localized('skippedLabel'), String(report.skipped ?? 0), true))
  grid.appendChild(kvRow(localized('conflictsLabel'), String(report.conflicts ?? 0), true))
  grid.appendChild(kvRow(localized('mismatchedLabel'), String(report.mismatched ?? 0), true))
  const metadata = report.metadata || {}
  grid.appendChild(
    kvRow(
      'metadata',
      `concepts ${metadata.concepts ?? 0} · acl ${metadata.acl ?? 0} · fingerprints ${metadata.fingerprints ?? 0} · cursors ${metadata.cursors ?? 0}`,
      true,
    ),
  )
  card.appendChild(grid)

  const actions = Array.isArray(report.actions) ? report.actions : []
  const sub = el('div', 'sub-block')
  sub.appendChild(el('h3', 'sub-title', localized('actionsLogTitle')))
  table(
    sub,
    'backup-actions-caption',
    localized('actionsLogTitle'),
    ['concept_id', 'action'],
    actions.slice(0, 100).map((item) => [
      { node: el('span', 'mono', item.concept_id) },
      { node: el('span', 'mono dim', item.action) },
    ]),
    localized('noActions'),
  )
  card.appendChild(sub)
  return card
}

export function renderBackup(host, state, actions) {
  const wrap = el('div', 'backup')

  if (state.error) {
    const notice = el('div', 'notice')
    notice.appendChild(el('p', null, state.error))
    notice.appendChild(button(localized('retryAction'), 'btn compact', actions.onRetry))
    wrap.appendChild(notice)
  }

  wrap.appendChild(buildStatusCard(state))
  wrap.appendChild(buildArchivesCard(state, actions))
  wrap.appendChild(buildActionsCard(state, actions))
  wrap.appendChild(buildRestoreCard(state, actions))
  wrap.appendChild(buildReportCard(state))
  host.appendChild(wrap)
}

/** State factory so main.js keeps one object across re-renders. */
export function initialBackupState() {
  return {
    status: null,
    archives: [],
    report: null,
    uploadFile: null,
    uploadName: '',
    form: { name: '', mode: 'auto', conflict: 'archive', dryRun: false, force: false },
    busy: '',
    error: '',
    loaded: false,
  }
}
