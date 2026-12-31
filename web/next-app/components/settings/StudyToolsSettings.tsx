'use client'

import { useCallback, useEffect, useState } from 'react'
import Link from 'next/link'
import SettingsCard from './SettingsCard'
import { Switch } from '../ui/switch'
import {
  consolidateMemories,
  createExport,
  createMemory,
  createPage,
  deleteExport,
  deletePage,
  deletePlaybook,
  downloadExport,
  forgetMemory,
  getMemory,
  getPage,
  getPlaybook,
  getRawPrivacyExport,
  importPlaybook,
  listExports,
  listPages,
  listPlaybooks,
  setMemoryEnabled,
  type DataExport,
  type LearnerMemory,
  type LearningPage,
  type LearningPageSummary,
  type MemoryOverview,
  type Playbook,
  type PlaybookSummary,
} from '../../lib/learnerFeatures'

interface StudyToolsSettingsProps {
  highlightedId: string
}

const MEMORY_KINDS = ['preference', 'goal', 'background', 'note'] as const
const MEMORY_SENSITIVITIES = ['normal', 'sensitive'] as const

const DEFAULT_PAGE_HTML = `<!doctype html>
<html>
  <body style="font-family: system-ui, sans-serif; padding: 1rem">
    <h2>Interactive concept</h2>
    <p>Edit this HTML in the page form, then save and open the preview.</p>
  </body>
</html>`

function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message.trim()) return err.message
  return fallback
}

function newIdempotencyKey(prefix: string): string {
  const cryptoObj = typeof globalThis !== 'undefined' ? globalThis.crypto : undefined
  if (cryptoObj && typeof cryptoObj.randomUUID === 'function') {
    return `${prefix}-${cryptoObj.randomUUID()}`
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

function downloadBlob(blob: Blob, filename: string) {
  if (typeof document === 'undefined' || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
    return
  }
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function errorLabel(error: string, fallback: string): string {
  return error || fallback
}

export default function StudyToolsSettings({ highlightedId }: StudyToolsSettingsProps) {
  const [memory, setMemory] = useState<MemoryOverview>({ enabled: false, memories: [] })
  const [memoryBusy, setMemoryBusy] = useState(false)
  const [memoryMessage, setMemoryMessage] = useState('')
  const [memoryKind, setMemoryKind] = useState<string>('preference')
  const [memoryKey, setMemoryKey] = useState('')
  const [memoryContent, setMemoryContent] = useState('')
  const [memorySensitivity, setMemorySensitivity] = useState<string>('normal')

  const [playbooks, setPlaybooks] = useState<PlaybookSummary[]>([])
  const [playbookBusy, setPlaybookBusy] = useState(false)
  const [playbookMessage, setPlaybookMessage] = useState('')
  const [playbookDetail, setPlaybookDetail] = useState<Playbook | null>(null)
  const [playbookFile, setPlaybookFile] = useState<File | null>(null)

  const [pages, setPages] = useState<LearningPageSummary[]>([])
  const [pageBusy, setPageBusy] = useState(false)
  const [pageMessage, setPageMessage] = useState('')
  const [pageDetail, setPageDetail] = useState<LearningPage | null>(null)
  const [pageTitle, setPageTitle] = useState('')
  const [pageDescription, setPageDescription] = useState('')
  const [pageHTML, setPageHTML] = useState(DEFAULT_PAGE_HTML)

  const [exports, setExports] = useState<DataExport[]>([])
  const [exportBusy, setExportBusy] = useState(false)
  const [exportMessage, setExportMessage] = useState('')
  const [exportsLocked, setExportsLocked] = useState(false)

  const loadMemory = useCallback(async () => {
    try {
      setMemory(await getMemory())
    } catch (err) {
      setMemoryMessage(errorMessage(err, 'Could not load memory settings.'))
    }
  }, [])

  const loadPlaybooks = useCallback(async () => {
    try {
      setPlaybooks(await listPlaybooks())
    } catch (err) {
      setPlaybookMessage(errorMessage(err, 'Could not load playbooks.'))
    }
  }, [])

  const loadPages = useCallback(async () => {
    try {
      setPages(await listPages())
    } catch (err) {
      setPageMessage(errorMessage(err, 'Could not load interactive pages.'))
    }
  }, [])

  const loadExports = useCallback(async () => {
    try {
      setExports(await listExports())
      setExportsLocked(false)
    } catch (err) {
      const message = errorMessage(err, 'Could not load exports.')
      setExportMessage(message)
      if (/plan|capability|upgrade|plus/i.test(message)) {
        setExportsLocked(true)
      }
    }
  }, [])

  useEffect(() => {
    void loadMemory()
    void loadPlaybooks()
    void loadPages()
    void loadExports()
  }, [loadMemory, loadPlaybooks, loadPages, loadExports])

  const handleMemoryToggle = async (enabled: boolean) => {
    setMemoryBusy(true)
    setMemoryMessage('')
    try {
      await setMemoryEnabled(enabled)
      await loadMemory()
      setMemoryMessage(enabled ? 'Persistent AI memory is enabled.' : 'Persistent AI memory is disabled.')
    } catch (err) {
      setMemoryMessage(errorMessage(err, 'Could not update memory settings.'))
    } finally {
      setMemoryBusy(false)
    }
  }

  const handleAddMemory = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!memoryContent.trim()) {
      setMemoryMessage('Enter memory content before adding a note.')
      return
    }
    setMemoryBusy(true)
    setMemoryMessage('')
    try {
      await createMemory({
        kind: memoryKind,
        key: memoryKey.trim() || undefined,
        content: memoryContent.trim(),
        sensitivity: memorySensitivity,
      })
      setMemoryKey('')
      setMemoryContent('')
      await loadMemory()
      setMemoryMessage('Memory note saved.')
    } catch (err) {
      setMemoryMessage(errorMessage(err, 'Could not save memory note.'))
    } finally {
      setMemoryBusy(false)
    }
  }

  const handleForgetMemory = async (memory: LearnerMemory) => {
    setMemoryBusy(true)
    setMemoryMessage('')
    try {
      await forgetMemory(memory.id)
      await loadMemory()
      setMemoryMessage('Memory note forgotten.')
    } catch (err) {
      setMemoryMessage(errorMessage(err, 'Could not forget memory note.'))
    } finally {
      setMemoryBusy(false)
    }
  }

  const handleConsolidate = async () => {
    setMemoryBusy(true)
    setMemoryMessage('')
    try {
      const result = await consolidateMemories()
      await loadMemory()
      setMemoryMessage(
        result.forgotten_ids.length
          ? `Consolidated ${result.forgotten_ids.length} duplicate memory note(s).`
          : 'No duplicate memory notes found.',
      )
    } catch (err) {
      setMemoryMessage(errorMessage(err, 'Could not consolidate memory notes.'))
    } finally {
      setMemoryBusy(false)
    }
  }

  const handleImportPlaybook = async () => {
    if (!playbookFile) {
      setPlaybookMessage('Choose a SKILL.md, Markdown file or zip archive to import.')
      return
    }
    setPlaybookBusy(true)
    setPlaybookMessage('')
    try {
      const result = await importPlaybook(playbookFile, newIdempotencyKey('playbook'))
      setPlaybookFile(null)
      await loadPlaybooks()
      setPlaybookDetail(result.playbook)
      setPlaybookMessage(result.created ? 'Playbook imported.' : 'Playbook was already imported.')
    } catch (err) {
      setPlaybookMessage(errorMessage(err, 'Could not import playbook.'))
    } finally {
      setPlaybookBusy(false)
    }
  }

  const handleOpenPlaybook = async (id: string) => {
    setPlaybookBusy(true)
    setPlaybookMessage('')
    try {
      setPlaybookDetail(await getPlaybook(id))
    } catch (err) {
      setPlaybookMessage(errorMessage(err, 'Could not open playbook.'))
    } finally {
      setPlaybookBusy(false)
    }
  }

  const handleDeletePlaybook = async (id: string) => {
    setPlaybookBusy(true)
    setPlaybookMessage('')
    try {
      await deletePlaybook(id)
      if (playbookDetail?.id === id) setPlaybookDetail(null)
      await loadPlaybooks()
      setPlaybookMessage('Playbook deleted.')
    } catch (err) {
      setPlaybookMessage(errorMessage(err, 'Could not delete playbook.'))
    } finally {
      setPlaybookBusy(false)
    }
  }

  const handleCreatePage = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!pageTitle.trim()) {
      setPageMessage('Enter a page title before creating a page.')
      return
    }
    setPageBusy(true)
    setPageMessage('')
    try {
      const result = await createPage({
        title: pageTitle.trim(),
        description: pageDescription.trim() || undefined,
        html: pageHTML,
        idempotency_key: newIdempotencyKey('page'),
      })
      setPageTitle('')
      setPageDescription('')
      setPageDetail(result.page)
      await loadPages()
      setPageMessage(result.created ? 'Interactive page created.' : 'Interactive page already exists.')
    } catch (err) {
      setPageMessage(errorMessage(err, 'Could not create interactive page.'))
    } finally {
      setPageBusy(false)
    }
  }

  const handleOpenPage = async (id: string) => {
    setPageBusy(true)
    setPageMessage('')
    try {
      setPageDetail(await getPage(id))
    } catch (err) {
      setPageMessage(errorMessage(err, 'Could not open interactive page.'))
    } finally {
      setPageBusy(false)
    }
  }

  const handleDeletePage = async (id: string) => {
    setPageBusy(true)
    setPageMessage('')
    try {
      await deletePage(id)
      if (pageDetail?.id === id) setPageDetail(null)
      await loadPages()
      setPageMessage('Interactive page deleted.')
    } catch (err) {
      setPageMessage(errorMessage(err, 'Could not delete interactive page.'))
    } finally {
      setPageBusy(false)
    }
  }

  const handleRawExport = async () => {
    setExportBusy(true)
    setExportMessage('')
    try {
      const data = await getRawPrivacyExport()
      const stamp = new Date().toISOString().slice(0, 10)
      downloadBlob(
        new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }),
        `mathua-privacy-export-${stamp}.json`,
      )
      setExportMessage('Privacy export downloaded.')
    } catch (err) {
      setExportMessage(errorMessage(err, 'Could not download privacy export.'))
    } finally {
      setExportBusy(false)
    }
  }

  const handleCreateExport = async (kind: 'study_report' | 'transcript_csv') => {
    setExportBusy(true)
    setExportMessage('')
    try {
      const format = kind === 'transcript_csv' ? 'csv' : 'json'
      const result = await createExport(kind, format, newIdempotencyKey('export'))
      await loadExports()
      setExportMessage(
        result.export.status === 'ready' ? 'Export is ready.' : 'Export requested. Refresh status or download when ready.',
      )
    } catch (err) {
      const message = errorMessage(err, 'Could not request export.')
      setExportMessage(message)
      if (/plan|capability|upgrade|plus/i.test(message)) {
        setExportsLocked(true)
      }
    } finally {
      setExportBusy(false)
    }
  }

  const handleDownloadExport = async (item: DataExport) => {
    setExportBusy(true)
    setExportMessage('')
    try {
      const blob = await downloadExport(item.id)
      const fallback = item.kind === 'transcript_csv' ? 'mathua-transcript.csv' : 'mathua-study-report.json'
      downloadBlob(blob, item.filename || fallback)
      setExportMessage('Export downloaded.')
    } catch (err) {
      setExportMessage(errorMessage(err, 'Could not download export.'))
    } finally {
      setExportBusy(false)
    }
  }

  const handleDeleteExport = async (id: string) => {
    setExportBusy(true)
    setExportMessage('')
    try {
      await deleteExport(id)
      await loadExports()
      setExportMessage('Export deleted.')
    } catch (err) {
      setExportMessage(errorMessage(err, 'Could not delete export.'))
    } finally {
      setExportBusy(false)
    }
  }

  const inputClass =
    'w-full min-h-[42px] rounded-none border border-mathua-border bg-mathua-bg px-3 font-mono text-xs text-mathua-primary focus:border-mathua-blue focus:outline-none'
  const buttonClass =
    'min-h-[38px] rounded-none border border-mathua-blue px-3 font-mono text-xs text-mathua-blue hover:bg-mathua-blue-faint disabled:opacity-50'
  const secondaryButtonClass =
    'min-h-[34px] rounded-none border border-mathua-border px-3 font-mono text-xs text-mathua-secondary hover:border-mathua-blue hover:text-mathua-blue disabled:opacity-50'
  const cardSpan = highlightedId ? 'lg:col-span-2' : ''

  return (
    <div className="grid gap-5 lg:grid-cols-2 items-start">
      <div className={cardSpan}>
        <SettingsCard
          id="setting-persistent-memory"
          title="Persistent AI memory"
          description="Optional learner notes that cited AI answers may reference when your provider policy allows identified study data. Memory never changes mastery or grading."
          highlighted={highlightedId === 'setting-persistent-memory'}
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <p className="font-mono text-xs text-mathua-primary">
                {memory.enabled ? 'Memory is enabled' : 'Memory is off by default'}
              </p>
              <p className="mt-1 text-xs text-mathua-muted">
                {memory.enabled
                  ? memory.egress_allowed
                    ? 'An eligible AI provider can use these notes in cited answers. Notes are passed as untrusted reference text.'
                    : 'No current AI provider permits identified data, so these notes stay out of AI prompts.'
                  : 'Turn memory on to store preferences, goals or background notes for your own AI answers.'}
              </p>
            </div>
            <Switch
              checked={memory.enabled}
              disabled={memoryBusy}
              onCheckedChange={(checked) => void handleMemoryToggle(checked)}
              aria-label="Enable persistent AI memory"
            />
          </div>

          {memoryMessage ? (
            <p role="status" className="mt-3 text-xs text-mathua-muted">
              {memoryMessage}
            </p>
          ) : null}

          <form onSubmit={(event) => void handleAddMemory(event)} className="mt-4 grid gap-2">
            <div className="grid gap-2 sm:grid-cols-[140px_1fr_130px]">
              <label className="min-w-0">
                <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">Kind</span>
                <select
                  aria-label="Memory kind"
                  value={memoryKind}
                  onChange={(event) => setMemoryKind(event.target.value)}
                  disabled={!memory.enabled || memoryBusy}
                  className={inputClass}
                >
                  {MEMORY_KINDS.map((kind) => (
                    <option key={kind} value={kind}>
                      {kind}
                    </option>
                  ))}
                </select>
              </label>
              <label className="min-w-0">
                <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">
                  Key (optional)
                </span>
                <input
                  aria-label="Memory key"
                  value={memoryKey}
                  onChange={(event) => setMemoryKey(event.target.value)}
                  disabled={!memory.enabled || memoryBusy}
                  maxLength={128}
                  placeholder="exam-date"
                  className={inputClass}
                />
              </label>
              <label className="min-w-0">
                <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">
                  Sensitivity
                </span>
                <select
                  aria-label="Memory sensitivity"
                  value={memorySensitivity}
                  onChange={(event) => setMemorySensitivity(event.target.value)}
                  disabled={!memory.enabled || memoryBusy}
                  className={inputClass}
                >
                  {MEMORY_SENSITIVITIES.map((value) => (
                    <option key={value} value={value}>
                      {value}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label className="min-w-0">
              <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">Content</span>
              <textarea
                aria-label="Memory content"
                value={memoryContent}
                onChange={(event) => setMemoryContent(event.target.value)}
                disabled={!memory.enabled || memoryBusy}
                maxLength={2000}
                rows={2}
                placeholder="I prefer worked examples before formal proofs."
                className={`${inputClass} py-2`}
              />
            </label>
            <div className="flex flex-wrap gap-2">
              <button type="submit" disabled={!memory.enabled || memoryBusy} className={buttonClass}>
                Add memory
              </button>
              <button
                type="button"
                disabled={!memory.enabled || memoryBusy}
                onClick={() => void handleConsolidate()}
                className={secondaryButtonClass}
              >
                Consolidate memories
              </button>
            </div>
          </form>

          <div className="mt-4 space-y-2">
            {memory.memories.length === 0 ? (
              <p className="text-xs text-mathua-muted">No saved memory notes.</p>
            ) : (
              memory.memories.map((note) => (
                <div key={note.id} className="flex items-start justify-between gap-3 border border-mathua-border px-3 py-2">
                  <div className="min-w-0">
                    <p className="font-mono text-[11px] uppercase tracking-wider text-mathua-blue">
                      {note.kind}
                      {note.key ? ` / ${note.key}` : ''}
                      {note.sensitivity === 'sensitive' ? ' / sensitive' : ''}
                    </p>
                    <p className="mt-1 break-words text-xs text-mathua-primary">{note.content}</p>
                  </div>
                  <button
                    type="button"
                    disabled={memoryBusy}
                    onClick={() => void handleForgetMemory(note)}
                    className={secondaryButtonClass}
                  >
                    Forget
                  </button>
                </div>
              ))
            )}
          </div>
        </SettingsCard>
      </div>

      <SettingsCard
        id="setting-playbooks"
        title="Playbooks"
        description="Import Agent-Skills playbooks as read-only reference text. Mathua never executes playbook code and strips self-activating flags on import."
        highlighted={highlightedId === 'setting-playbooks'}
      >
        <div className="flex flex-wrap items-center gap-2">
          <label className="min-w-0 flex-1">
            <span className="sr-only">Playbook file</span>
            <input
              aria-label="Playbook file"
              type="file"
              accept=".md,.markdown,.txt,.zip,text/markdown,text/plain,application/zip"
              onChange={(event) => setPlaybookFile(event.target.files?.[0] ?? null)}
              className="block w-full text-xs text-mathua-secondary"
            />
          </label>
          <button type="button" disabled={playbookBusy} onClick={() => void handleImportPlaybook()} className={buttonClass}>
            Import playbook
          </button>
        </div>
        {playbookMessage ? (
          <p role="status" className="mt-3 text-xs text-mathua-muted">
            {errorLabel(playbookMessage, '')}
          </p>
        ) : null}
        <div className="mt-4 space-y-2">
          {playbooks.length === 0 ? (
            <p className="text-xs text-mathua-muted">No playbooks imported yet.</p>
          ) : (
            playbooks.map((item) => (
              <div key={item.id} className="flex items-start justify-between gap-3 border border-mathua-border px-3 py-2">
                <div className="min-w-0">
                  <p className="font-mono text-xs text-mathua-primary">{item.name}</p>
                  {item.description ? <p className="mt-1 text-xs text-mathua-muted">{item.description}</p> : null}
                </div>
                <div className="flex shrink-0 gap-2">
                  <button
                    type="button"
                    disabled={playbookBusy}
                    onClick={() => void handleOpenPlaybook(item.id)}
                    className={secondaryButtonClass}
                  >
                    Open
                  </button>
                  <button
                    type="button"
                    disabled={playbookBusy}
                    onClick={() => void handleDeletePlaybook(item.id)}
                    className={secondaryButtonClass}
                  >
                    Delete
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
        {playbookDetail ? (
          <div className="mt-4 border border-mathua-border p-3">
            <div className="flex items-center justify-between gap-3">
              <p className="font-mono text-xs text-mathua-primary">{playbookDetail.name}</p>
              <button type="button" onClick={() => setPlaybookDetail(null)} className={secondaryButtonClass}>
                Close
              </button>
            </div>
            <pre className="mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-words bg-mathua-code p-3 font-mono text-[11px] text-mathua-primary">
              {playbookDetail.instructions}
            </pre>
            {playbookDetail.references?.length ? (
              <p className="mt-2 text-xs text-mathua-muted">
                {playbookDetail.references.length} reference file(s) stored with this playbook.
              </p>
            ) : null}
          </div>
        ) : null}
      </SettingsCard>

      <SettingsCard
        id="setting-interactive-pages"
        title="Interactive HTML pages"
        description="Create offline HTML learning pages validated for network, parent-access and storage restrictions. Previews render in an opaque sandbox without same-origin access."
        highlighted={highlightedId === 'setting-interactive-pages'}
      >
        <form onSubmit={(event) => void handleCreatePage(event)} className="grid gap-2">
          <label className="min-w-0">
            <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">Title</span>
            <input
              aria-label="Page title"
              value={pageTitle}
              onChange={(event) => setPageTitle(event.target.value)}
              maxLength={200}
              className={inputClass}
            />
          </label>
          <label className="min-w-0">
            <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">
              Description (optional)
            </span>
            <input
              aria-label="Page description"
              value={pageDescription}
              onChange={(event) => setPageDescription(event.target.value)}
              maxLength={1000}
              className={inputClass}
            />
          </label>
          <label className="min-w-0">
            <span className="mb-1 block font-mono text-[11px] uppercase tracking-wider text-mathua-muted">HTML</span>
            <textarea
              aria-label="Page HTML"
              value={pageHTML}
              onChange={(event) => setPageHTML(event.target.value)}
              rows={5}
              className={`${inputClass} py-2 font-mono`}
            />
          </label>
          <p className="text-[11px] text-mathua-muted">
            Up to 512 KiB. External links, forms, fetch, storage, cookies and parent-frame access are rejected.
          </p>
          <div>
            <button type="submit" disabled={pageBusy} className={buttonClass}>
              Create page
            </button>
          </div>
        </form>
        {pageMessage ? (
          <p role="status" className="mt-3 text-xs text-mathua-muted">
            {pageMessage}
          </p>
        ) : null}
        <div className="mt-4 space-y-2">
          {pages.length === 0 ? (
            <p className="text-xs text-mathua-muted">No interactive pages yet.</p>
          ) : (
            pages.map((item) => (
              <div key={item.id} className="flex items-start justify-between gap-3 border border-mathua-border px-3 py-2">
                <div className="min-w-0">
                  <p className="font-mono text-xs text-mathua-primary">{item.title}</p>
                  {item.description ? <p className="mt-1 text-xs text-mathua-muted">{item.description}</p> : null}
                </div>
                <div className="flex shrink-0 gap-2">
                  <button
                    type="button"
                    disabled={pageBusy}
                    onClick={() => void handleOpenPage(item.id)}
                    className={secondaryButtonClass}
                  >
                    Preview
                  </button>
                  <button
                    type="button"
                    disabled={pageBusy}
                    onClick={() => void handleDeletePage(item.id)}
                    className={secondaryButtonClass}
                  >
                    Delete
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
        {pageDetail ? (
          <div className="mt-4 border border-mathua-border p-3">
            <div className="flex items-center justify-between gap-3">
              <p className="font-mono text-xs text-mathua-primary">{pageDetail.title}</p>
              <button type="button" onClick={() => setPageDetail(null)} className={secondaryButtonClass}>
                Close
              </button>
            </div>
            <iframe
              title={`Interactive page preview: ${pageDetail.title}`}
              sandbox="allow-scripts"
              referrerPolicy="no-referrer"
              srcDoc={pageDetail.html}
              className="mt-3 h-64 w-full border border-mathua-border bg-white"
            />
          </div>
        ) : null}
      </SettingsCard>

      <SettingsCard
        id="setting-exports"
        title="Exports"
        description="Download raw privacy data for free or request formatted Plus study reports and transcript CSV files. Formatted exports expire after 24 hours."
        highlighted={highlightedId === 'setting-exports'}
      >
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" disabled={exportBusy} onClick={() => void handleRawExport()} className={buttonClass}>
            Download privacy export
          </button>
          <button
            type="button"
            disabled={exportBusy}
            onClick={() => void loadExports()}
            className={secondaryButtonClass}
          >
            Refresh
          </button>
        </div>
        <p className="mt-2 text-xs text-mathua-muted">
          Raw privacy export includes your profile, progress and answers. It never includes credentials, tokens or
          private model history.
        </p>

        {exportMessage ? (
          <p role="status" className="mt-3 text-xs text-mathua-muted">
            {exportMessage}
          </p>
        ) : null}

        <div className="mt-4 border-t border-mathua-border pt-4">
          <p className="font-mono text-xs text-mathua-primary">Formatted exports</p>
          {exportsLocked ? (
            <p className="mt-2 text-xs text-mathua-muted">
              Formatted study reports and transcript CSV exports are part of Mathua Plus.{' '}
              <Link href="/upgrade" className="text-mathua-blue hover:text-mathua-blue-hover">
                See Plus
              </Link>
              .
            </p>
          ) : (
            <div className="mt-2 flex flex-wrap gap-2">
              <button
                type="button"
                disabled={exportBusy}
                onClick={() => void handleCreateExport('study_report')}
                className={buttonClass}
              >
                Request study report
              </button>
              <button
                type="button"
                disabled={exportBusy}
                onClick={() => void handleCreateExport('transcript_csv')}
                className={buttonClass}
              >
                Request transcript CSV
              </button>
            </div>
          )}
          <div className="mt-4 space-y-2">
            {exports.length === 0 ? (
              <p className="text-xs text-mathua-muted">No formatted exports yet.</p>
            ) : (
              exports.map((item) => (
                <div key={item.id} className="flex items-start justify-between gap-3 border border-mathua-border px-3 py-2">
                  <div className="min-w-0">
                    <p className="font-mono text-xs text-mathua-primary">
                      {item.kind === 'transcript_csv' ? 'Transcript CSV' : 'Study report'} · {item.status}
                    </p>
                    <p className="mt-1 text-[11px] text-mathua-muted">
                      {item.filename ? `${item.filename} · ` : ''}
                      {item.byte_size ? `${item.byte_size} bytes` : 'Pending'}
                      {item.last_error ? ` · ${item.last_error}` : ''}
                    </p>
                  </div>
                  <div className="flex shrink-0 flex-wrap justify-end gap-2">
                    {item.status === 'ready' ? (
                      <button
                        type="button"
                        disabled={exportBusy}
                        onClick={() => void handleDownloadExport(item)}
                        className={secondaryButtonClass}
                      >
                        Download
                      </button>
                    ) : null}
                    <button
                      type="button"
                      disabled={exportBusy}
                      onClick={() => void handleDeleteExport(item.id)}
                      className={secondaryButtonClass}
                    >
                      Delete
                    </button>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      </SettingsCard>
    </div>
  )
}
