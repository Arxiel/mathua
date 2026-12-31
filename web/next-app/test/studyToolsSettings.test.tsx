import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import StudyToolsSettings from '../components/settings/StudyToolsSettings'

const {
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
} = vi.hoisted(() => ({
  consolidateMemories: vi.fn(),
  createExport: vi.fn(),
  createMemory: vi.fn(),
  createPage: vi.fn(),
  deleteExport: vi.fn(),
  deletePage: vi.fn(),
  deletePlaybook: vi.fn(),
  downloadExport: vi.fn(),
  forgetMemory: vi.fn(),
  getMemory: vi.fn(),
  getPage: vi.fn(),
  getPlaybook: vi.fn(),
  getRawPrivacyExport: vi.fn(),
  importPlaybook: vi.fn(),
  listExports: vi.fn(),
  listPages: vi.fn(),
  listPlaybooks: vi.fn(),
  setMemoryEnabled: vi.fn(),
}))

vi.mock('../lib/learnerFeatures', () => ({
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
}))

const memoryNote = {
  id: 'mem_1',
  kind: 'preference',
  key: 'style',
  content: 'I prefer worked examples before formal proofs.',
  sensitivity: 'normal',
  source: 'learner',
  version: 1,
  forgotten: false,
  created_at: '2026-12-31T00:00:00Z',
  updated_at: '2026-12-31T00:00:00Z',
}

const playbookSummary = {
  id: 'pbk_1',
  slug: 'socratic-tutor',
  name: 'Socratic tutor',
  description: 'Ask guiding questions instead of giving the answer.',
  version: '1.0.0',
  checksum: 'abc',
  created_at: '2026-12-31T00:00:00Z',
  updated_at: '2026-12-31T00:00:00Z',
}

const pageSummary = {
  id: 'page_1',
  title: 'Unit circle explorer',
  description: 'Drag around the circle.',
  version: 1,
  sha256: 'def',
  created_at: '2026-12-31T00:00:00Z',
  updated_at: '2026-12-31T00:00:00Z',
}

const pageDetail = {
  ...pageSummary,
  html: '<!doctype html><html><body><p>Unit circle</p></body></html>',
}

function setupBaseMocks() {
  let enabled = false
  let memories: typeof memoryNote[] = []
  getMemory.mockImplementation(async () => ({
    enabled,
    memories: [...memories],
    egress_allowed: enabled,
  }))
  setMemoryEnabled.mockImplementation(async (next: boolean) => {
    enabled = next
    return { enabled, updated_at: '2026-12-31T00:00:00Z' }
  })
  createMemory.mockImplementation(async (input: { kind: string; key?: string; content: string; sensitivity?: string }) => {
    const note = { ...memoryNote, id: 'mem_2', kind: input.kind, key: input.key ?? '', content: input.content }
    memories = [note]
    return { memory: note, created: true }
  })
  forgetMemory.mockImplementation(async (id: string) => {
    memories = memories.filter((m) => m.id !== id)
  })
  consolidateMemories.mockResolvedValue({ forgotten_ids: [], memories: [] })
  listPlaybooks.mockResolvedValue([])
  listPages.mockResolvedValue([])
  listExports.mockResolvedValue([])
  getRawPrivacyExport.mockResolvedValue({ profile: { name: 'Ada' }, courses: [] })
  downloadExport.mockResolvedValue(new Blob(['report'], { type: 'application/json' }))
}

beforeEach(() => {
  vi.clearAllMocks()
  setupBaseMocks()
})

describe('StudyToolsSettings', () => {
  it('enables memory, adds a note and forgets it', async () => {
    render(<StudyToolsSettings highlightedId="" />)
    await waitFor(() => expect(getMemory).toHaveBeenCalled())
    const toggle = screen.getByRole('switch', { name: 'Enable persistent AI memory' })
    expect(screen.getByText('Memory is off by default')).toBeInTheDocument()
    expect(screen.getByLabelText('Memory content')).toBeDisabled()

    fireEvent.click(toggle)
    await waitFor(() => expect(setMemoryEnabled).toHaveBeenCalledWith(true))
    expect(await screen.findByText('Memory is enabled')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Memory kind'), { target: { value: 'goal' } })
    fireEvent.change(screen.getByLabelText('Memory content'), {
      target: { value: 'Finish linear algebra review by Friday.' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add memory' }))
    await waitFor(() =>
      expect(createMemory).toHaveBeenCalledWith({
        kind: 'goal',
        key: undefined,
        content: 'Finish linear algebra review by Friday.',
        sensitivity: 'normal',
      }),
    )
    expect(await screen.findByText('Finish linear algebra review by Friday.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Forget' }))
    await waitFor(() => expect(forgetMemory).toHaveBeenCalledWith('mem_2'))
    expect(await screen.findByText('No saved memory notes.')).toBeInTheDocument()
  })

  it('imports, opens and deletes a playbook', async () => {
    listPlaybooks.mockResolvedValueOnce([playbookSummary]).mockResolvedValue([playbookSummary])
    getPlaybook.mockResolvedValue({
      ...playbookSummary,
      instructions: 'Ask one guiding question at a time.',
      references: [{ path: 'references/questions.md', content: 'Examples' }],
      provenance: {},
    })
    importPlaybook.mockResolvedValue({
      playbook: {
        ...playbookSummary,
        instructions: 'Ask one guiding question at a time.',
        references: [],
        provenance: {},
      },
      created: true,
    })
    deletePlaybook.mockResolvedValue(undefined)

    render(<StudyToolsSettings highlightedId="" />)
    expect(await screen.findByText('Socratic tutor')).toBeInTheDocument()

    const file = new File(['# Socratic tutor'], 'SKILL.md', { type: 'text/markdown' })
    fireEvent.change(screen.getByLabelText('Playbook file'), { target: { files: [file] } })
    fireEvent.click(screen.getByRole('button', { name: 'Import playbook' }))
    await waitFor(() => expect(importPlaybook).toHaveBeenCalled())
    expect(importPlaybook.mock.calls[0][0]).toBe(file)
    expect(importPlaybook.mock.calls[0][1]).toMatch(/^playbook-/)
    expect(await screen.findByText('Playbook imported.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Open' }))
    expect(await screen.findByText('Ask one guiding question at a time.')).toBeInTheDocument()
    expect(screen.getByText('1 reference file(s) stored with this playbook.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(deletePlaybook).toHaveBeenCalledWith('pbk_1'))
  })

  it('creates an interactive page and renders it in an opaque script-only sandbox', async () => {
    listPages.mockResolvedValue([pageSummary])
    getPage.mockResolvedValue(pageDetail)
    createPage.mockResolvedValue({ page: pageDetail, created: true })

    render(<StudyToolsSettings highlightedId="" />)
    fireEvent.change(screen.getByLabelText('Page title'), { target: { value: 'Unit circle explorer' } })
    fireEvent.change(screen.getByLabelText('Page HTML'), {
      target: { value: '<!doctype html><html><body><p>Unit circle</p></body></html>' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create page' }))
    await waitFor(() => expect(createPage).toHaveBeenCalled())
    expect(createPage.mock.calls[0][0]).toMatchObject({
      title: 'Unit circle explorer',
      html: '<!doctype html><html><body><p>Unit circle</p></body></html>',
    })
    expect(createPage.mock.calls[0][0].idempotency_key).toMatch(/^page-/)

    const frame = await screen.findByTitle('Interactive page preview: Unit circle explorer')
    expect(frame.tagName).toBe('IFRAME')
    expect(frame.getAttribute('sandbox')).toBe('allow-scripts')
    expect(frame.getAttribute('sandbox')).not.toContain('allow-same-origin')
    expect(frame.getAttribute('referrerpolicy')).toBe('no-referrer')
    expect(frame.getAttribute('srcdoc')).toContain('Unit circle')
  })

  it('shows the Plus state for formatted exports and downloads the free privacy export', async () => {
    listExports.mockRejectedValue(new Error('capability not available on this plan'))

    render(<StudyToolsSettings highlightedId="" />)
    expect(await screen.findByText(/part of Mathua Plus/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See Plus' })).toHaveAttribute('href', '/upgrade')

    fireEvent.click(screen.getByRole('button', { name: 'Download privacy export' }))
    await waitFor(() => expect(getRawPrivacyExport).toHaveBeenCalled())
    expect(await screen.findByText('Privacy export downloaded.')).toBeInTheDocument()
  })

  it('requests and downloads readable formatted exports', async () => {
    const ready = {
      id: 'exp_1',
      kind: 'transcript_csv',
      format: 'csv',
      status: 'ready',
      filename: 'mathua-transcript.csv',
      byte_size: 42,
      created_at: '2026-12-31T00:00:00Z',
      updated_at: '2026-12-31T00:00:00Z',
    }
    listExports.mockResolvedValue([ready])
    createExport.mockResolvedValue({ export: { ...ready, status: 'queued' }, created: true })

    render(<StudyToolsSettings highlightedId="" />)
    fireEvent.click(screen.getByRole('button', { name: 'Request transcript CSV' }))
    await waitFor(() =>
      expect(createExport).toHaveBeenCalledWith('transcript_csv', 'csv', expect.stringMatching(/^export-/)),
    )

    fireEvent.click((await screen.findAllByRole('button', { name: 'Download' }))[0])
    await waitFor(() => expect(downloadExport).toHaveBeenCalledWith('exp_1'))
    expect(await screen.findByText('Export downloaded.')).toBeInTheDocument()
  })
})
