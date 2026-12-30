import { API_BASE } from './apiBase'
import { authedFetch } from './auth'
import type { AIPublicTurn, AITurn, AITurnEvent } from './apiContracts.generated'

export interface AITurnCreateResponse {
  turn: AITurn
  created: boolean
}

export interface AITurnListResponse {
  turns: AITurn[]
}

export interface AITurnResponse {
  turn: AITurn
}

export interface AITurnEventsResponse {
  events: AITurnEvent[]
}

export interface AITurnReplyResponse {
  event: AITurnEvent
}

export interface AITurnHistoryResponse {
  turns: AIPublicTurn[]
}

async function readTurnJSON<T>(res: Response, fallback: string): Promise<T> {
  if (!res.ok) {
    let message = fallback
    try {
      const body = (await res.json()) as { error?: string }
      if (body.error) message = body.error
    } catch {
      // Keep the caller-facing fallback when the body is not JSON.
    }
    throw new Error(message)
  }
  return (await res.json()) as T
}

export async function createAITurn(
  capability: string,
  request: Record<string, unknown>,
  idempotencyKey: string,
  workspaceId?: string,
): Promise<AITurnCreateResponse> {
  const res = await authedFetch(`${API_BASE}/api/ai/turns`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify({ capability, workspace_id: workspaceId, idempotency_key: idempotencyKey, request }),
  })
  return readTurnJSON<AITurnCreateResponse>(res, `AI turn request failed: ${res.status}`)
}

export async function listAITurns(limit?: number): Promise<AITurnListResponse> {
  const query = limit ? `?limit=${limit}` : ''
  const res = await authedFetch(`${API_BASE}/api/ai/turns${query}`)
  return readTurnJSON<AITurnListResponse>(res, `AI turn list failed: ${res.status}`)
}

export async function getAITurn(id: string): Promise<AITurnResponse> {
  const res = await authedFetch(`${API_BASE}/api/ai/turns/${encodeURIComponent(id)}`)
  return readTurnJSON<AITurnResponse>(res, `AI turn fetch failed: ${res.status}`)
}

export async function listAITurnEvents(
  id: string,
  after = 0,
  limit?: number,
): Promise<AITurnEventsResponse> {
  const params = new URLSearchParams({ after: String(after) })
  if (limit) params.set('limit', String(limit))
  const res = await authedFetch(`${API_BASE}/api/ai/turns/${encodeURIComponent(id)}/events?${params}`)
  return readTurnJSON<AITurnEventsResponse>(res, `AI turn events failed: ${res.status}`)
}

export async function cancelAITurn(id: string): Promise<AITurnResponse> {
  const res = await authedFetch(`${API_BASE}/api/ai/turns/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
  return readTurnJSON<AITurnResponse>(res, `AI turn cancel failed: ${res.status}`)
}

export async function replyToAITurn(id: string, payload: Record<string, unknown>): Promise<AITurnReplyResponse> {
  const res = await authedFetch(`${API_BASE}/api/ai/turns/${encodeURIComponent(id)}/reply`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
  return readTurnJSON<AITurnReplyResponse>(res, `AI turn reply failed: ${res.status}`)
}

export async function getAITurnHistory(id: string): Promise<AITurnHistoryResponse> {
  const res = await authedFetch(`${API_BASE}/api/ai/turns/${encodeURIComponent(id)}/history`)
  return readTurnJSON<AITurnHistoryResponse>(res, `AI turn history failed: ${res.status}`)
}
