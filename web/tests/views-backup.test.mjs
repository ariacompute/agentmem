import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, findByText, installDom } from './helpers/dom.mjs'

let dom
let setLang
let renderBackup
let initialState

before(async () => {
  dom = installDom({ confirm: () => true })
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ renderBackup, initialBackupState: initialState } = await import('../src/views/backup.js'))
  setLang('en')
})

after(() => {
  dom.restore()
})

function render(overrides = {}) {
  const state = { ...initialState(), ...overrides }
  const host = dom.document.createElement('div')
  const calls = []
  const isEvent = (value) =>
    value && typeof value === 'object' && 'type' in value && 'target' in value
  const actions = new Proxy(
    {},
    {
      get(_, name) {
        return (...args) => calls.push([name, ...args.filter((arg) => !isEvent(arg))])
      },
    },
  )
  renderBackup(host, state, actions)
  return { host, calls, state }
}

const ARCHIVE = 'agentmem-backup-20261202T101500123Z.tar.gz'

describe('backup view', () => {
  it('renders the empty state and every unavailable control without a snapshot', () => {
    const { host, calls } = render({
      failure: { code: 'network', status: 0, detail: 'boom', scope: '', hasToken: false },
    })

    const notice = descendants(host).find((node) => node._classes.has('notice'))
    assert.ok(notice && notice.textContent.includes('boom'))
    findByText(host, 'btn', 'Retry').click()
    assert.deepEqual(calls, [['onRetry']])

    assert.ok(descendants(host).some((node) => node.textContent === 'Scheduled backups off'))
    assert.ok(descendants(host).some((node) => node.textContent === 'Never'))
    assert.ok(descendants(host).some((node) => node.textContent === 'No archive yet. Create one or upload a .tar.gz.'))
    assert.ok(descendants(host).some((node) => node.textContent === 'No report yet.'))

    const create = findByText(host, 'btn', 'Create backup now')
    create.click()
    assert.deepEqual(calls.at(-1), ['onCreate'])

    const selects = descendants(host).filter((node) => node.tagName === 'SELECT')
    assert.equal(selects[0].disabled, true, 'an empty archive list disables the selector')
    assert.equal(selects[0].value, '-')
    const restore = findByText(host, 'btn', 'Restore archive')
    assert.equal(restore.disabled, true)
    restore.click()
    assert.equal(
      calls.filter(([name]) => name === 'onRestore').length,
      0,
      'the placeholder archive must never restore',
    )
  })

  it('keeps the draft, the picker and the confirmation wired to the actions', () => {
    let confirmed = false
    dom.window.confirm = () => confirmed
    const { host, calls, state } = render({
      status: {
        scheduled: true,
        running: true,
        interval_ms: 21600000,
        keep: 7,
        last: { at: '2026-12-02T10:15:00Z', status: 'ok', bytes: 1234 },
        max_upload_bytes: 4096,
      },
      archives: [{ name: ARCHIVE, created_at: '2026-12-02T10:15:00.123Z', size_bytes: 1234, counts: { bodies: 2 } }],
      busy: 'create',
      uploadFile: { name: ARCHIVE },
      uploadName: ARCHIVE,
    })

    assert.ok(descendants(host).some((node) => node.textContent === 'Scheduled backups on'))
    assert.ok(descendants(host).some((node) => node.textContent === 'Running'))
    assert.ok(descendants(host).some((node) => node.textContent === 'Keep7'))
    assert.ok(descendants(host).some((node) => node.textContent === ARCHIVE))

    const create = findByText(host, 'btn', 'Creating…')
    assert.equal(create.disabled, true)

    const download = findByText(host, 'btn', 'Download')
    download.click()
    assert.deepEqual(calls.at(-1), ['onDownload', ARCHIVE])

    const fileInput = descendants(host).find((node) => node.tagName === 'INPUT' && node.type === 'file')
    const file = { name: ARCHIVE }
    fileInput.files = [file]
    fileInput.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onPick', file])
    const nameInput = descendants(host).find((node) => node.tagName === 'INPUT' && node.type === 'text')
    assert.equal(nameInput.value, ARCHIVE, 'the derived name lands in the text field')
    nameInput.value = 'custom.tar.gz'
    nameInput.dispatch('input')
    assert.deepEqual(calls.at(-1), ['onUploadName', 'custom.tar.gz'])

    fileInput.files = []
    fileInput.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onPick', null])

    const modeSelect = descendants(host).filter((node) => node.tagName === 'SELECT')[1]
    modeSelect.value = 'merge'
    modeSelect.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onForm', 'mode', 'merge'])

    const dryRun = descendants(host).find((node) => node.type === 'checkbox')
    dryRun.checked = true
    dryRun.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onForm', 'dryRun', true])

    const restore = findByText(host, 'btn', 'Restore archive')
    restore.click()
    assert.equal(calls.filter(([name]) => name === 'onRestore').length, 0)

    confirmed = true
    restore.click()
    assert.deepEqual(calls.at(-1), ['onRestore', ARCHIVE])
    assert.equal(state.form.name, '', 'the view never mutates the state itself')
  })

  it('marks an archive whose manifest could not be read', () => {
    const { host } = render({
      archives: [
        { name: ARCHIVE, created_at: '2026-12-02T10:15:00.123Z', size_bytes: 1234, manifest_unreadable: true },
      ],
    })

    assert.ok(descendants(host).some((node) => node.textContent === ARCHIVE))
    assert.ok(
      descendants(host).some((node) => node.textContent === 'Unreadable'),
      'an unreadable manifest must not render as an empty archive',
    )
  })

  it('renders a full report, including the first 100 actions', () => {
    const { host } = render({
      archives: [{ name: ARCHIVE, created_at: '2026-12-02T10:15:00.123Z', size_bytes: 1234, counts: { bodies: 2 } }],
      form: { name: ARCHIVE, mode: 'merge', conflict: 'prefer_archive', dryRun: true, force: false },
      report: {
        mode: 'merge',
        dry_run: true,
        reindex_required: true,
        applied: 1,
        skipped: 2,
        conflicts: 3,
        mismatched: 4,
        metadata: { concepts: 5, acl: 6, fingerprints: 7, cursors: 8 },
        actions: [
          { concept_id: 'concepts/a', action: 'put' },
          { concept_id: 'concepts/b', action: 'skip' },
        ],
      },
    })

    assert.ok(descendants(host).some((node) => node.textContent === 'merge'))
    assert.ok(descendants(host).some((node) => node.textContent === 'dry_run'))
    assert.ok(descendants(host).some((node) => node.textContent === 'Graph and projections must be rebuilt.'))
    assert.ok(descendants(host).some((node) => node.textContent === 'concepts/a'))
    assert.ok(descendants(host).some((node) => node.textContent === 'skip'))
    assert.ok(
      descendants(host).some((node) =>
        node.textContent.includes('concepts 5 · acl 6 · fingerprints 7 · cursors 8'),
      ),
      'the metadata line is missing',
    )
  })

  it('falls back to zeros for a sparse report', () => {
    const { host } = render({ report: { applied: 0 } })
    assert.ok(descendants(host).some((node) => node.textContent === '-'))
    assert.ok(descendants(host).some((node) => node.textContent === 'apply'))
    assert.ok(descendants(host).some((node) => node.textContent === 'No report yet.'))
  })
})
