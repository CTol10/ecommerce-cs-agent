export interface Customer {
  id: number
  name: string
  email: string
  phone: string
}

export interface Conversation {
  id: number
  customer_id: number
  customer_name: string
  status: string
  created_at: string
}

export interface ApiMessage {
  id: number
  conversation_id: number
  role: 'customer' | 'agent' | 'system'
  content: string
  created_at: string
}

export interface Refund {
  id: number
  order_id: number
  order_no?: string
  customer_id: number
  customer_name?: string
  reason: string
  status: 'pending_approval' | 'approved' | 'rejected'
  reject_reason: string
  decided_by: string
  created_at?: string
  decided_at: string | null
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string }
}

/** ApiError 保留 HTTP 状态码，供调用方区分 404 等业务分支。 */
export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  if (!res.ok) {
    throw new ApiError(res.status, await readError(res))
  }
  return (await res.json()) as T
}

async function readError(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as ErrorEnvelope
    return body.error?.message ?? `请求失败（${res.status}）`
  } catch {
    return `请求失败（${res.status}）`
  }
}

export async function listCustomers(): Promise<Customer[]> {
  const data = await request<{ customers: Customer[] }>('/customers')
  return data.customers ?? []
}

export async function createConversation(customerId: number): Promise<Conversation> {
  const data = await request<{ conversation: Conversation }>('/conversations', {
    method: 'POST',
    body: JSON.stringify({ customer_id: customerId }),
  })
  return data.conversation
}

export async function getConversation(
  id: number,
): Promise<{ conversation: Conversation; messages: ApiMessage[] }> {
  return request<{ conversation: Conversation; messages: ApiMessage[] }>(`/conversations/${id}`)
}

export async function getLatestConversation(customerId: number): Promise<Conversation> {
  const data = await request<{ conversation: Conversation }>(
    `/conversations/latest?customer_id=${customerId}`,
  )
  return data.conversation
}

export async function listConversations(): Promise<Conversation[]> {
  const data = await request<{ conversations: Conversation[] }>('/conversations')
  return data.conversations ?? []
}

export async function listRefunds(): Promise<Refund[]> {
  const data = await request<{ refunds: Refund[] }>('/refunds')
  return data.refunds ?? []
}

export async function approveRefund(refundId: number, decidedBy: string): Promise<Refund> {
  const data = await request<{ refund: Refund }>(`/refunds/${refundId}/approve`, {
    method: 'POST',
    body: JSON.stringify({ decided_by: decidedBy }),
  })
  return data.refund
}

export async function rejectRefund(
  refundId: number,
  decidedBy: string,
  rejectReason: string,
): Promise<Refund> {
  const data = await request<{ refund: Refund }>(`/refunds/${refundId}/reject`, {
    method: 'POST',
    body: JSON.stringify({ decided_by: decidedBy, reject_reason: rejectReason }),
  })
  return data.refund
}

interface StreamEvent {
  type: 'delta' | 'done' | 'error'
  content?: string
  message?: string
}

/**
 * 以 SSE 流式发送顾客消息；每收到一个 delta 调用 onDelta。
 * 返回完整回复文本。
 */
export async function sendMessage(
  conversationId: number,
  content: string,
  onDelta: (delta: string) => void,
  signal?: AbortSignal,
): Promise<string> {
  const res = await fetch(`/api/conversations/${conversationId}/messages`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content }),
    signal,
  })
  if (!res.ok) {
    throw new Error(await readError(res))
  }
  if (!res.headers.get('Content-Type')?.includes('text/event-stream')) {
    throw new Error('服务端返回了非流式响应')
  }
  if (!res.body) {
    throw new Error('当前浏览器不支持流式响应')
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let full = ''
  let sawDone = false

  const handleEvent = (raw: string) => {
    for (const line of raw.split('\n')) {
      if (!line.startsWith('data:')) continue
      const payload = line.slice(5).trim()
      if (!payload) continue
      const event = JSON.parse(payload) as StreamEvent
      if (event.type === 'delta' && event.content) {
        full += event.content
        onDelta(event.content)
      } else if (event.type === 'done') {
        if (event.content) full = event.content
        sawDone = true
        return
      } else if (event.type === 'error') {
        throw new Error(event.message ?? '消息处理失败')
      }
    }
  }

  try {
    while (!sawDone) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let boundary = buffer.indexOf('\n\n')
      while (boundary >= 0) {
        const raw = buffer.slice(0, boundary)
        buffer = buffer.slice(boundary + 2)
        handleEvent(raw)
        if (sawDone) break
        boundary = buffer.indexOf('\n\n')
      }
    }
    if (!sawDone) {
      throw new Error('连接中断，请重试')
    }
    return full
  } finally {
    await reader.cancel().catch(() => undefined)
  }
}
