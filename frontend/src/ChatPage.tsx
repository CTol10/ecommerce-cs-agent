import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import {
  ApiError,
  createConversation,
  getConversation,
  getLatestConversation,
  listCustomers,
  sendMessage,
  type ApiMessage,
  type Conversation,
  type Customer,
} from './api'

interface Bubble {
  role: 'customer' | 'agent'
  content: string
  streaming?: boolean
}

interface ConversationView {
  conversation: Conversation
  messages: ApiMessage[]
}

interface ChatPageProps {
  /** URL 中的 /chat/:id；null 表示落地在 / 需要按「最近会话」定位。 */
  initialConversationId: number | null
}

const greeting = '您好，我是您的专属客服。可以帮您查询订单、商品信息、退款政策，或提交仅退款申请。'
// 只记住当前顾客（等同登录态）；会话身份由服务端最近会话与 URL 决定。
const customerStorageKey = 'cs-agent.customerId'

function messageOf(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback
}

function readStoredCustomerId(): number | null {
  const raw = window.localStorage.getItem(customerStorageKey)
  const id = raw == null ? Number.NaN : Number(raw)
  return Number.isInteger(id) && id > 0 ? id : null
}

function storeCustomerId(id: number) {
  window.localStorage.setItem(customerStorageKey, String(id))
}

function replaceChatUrl(conversationId: number) {
  const target = `/chat/${conversationId}`
  if (window.location.pathname !== target) {
    window.history.replaceState(null, '', target)
  }
}

function toBubbles(messages: ApiMessage[]): Bubble[] {
  if (messages.length === 0) return [{ role: 'agent', content: greeting }]
  return messages.map((message) => ({
    role: message.role === 'customer' ? 'customer' : 'agent',
    content: message.content,
  }))
}

/** 定位顾客最近会话；没有会话则新建（单店铺单线程，无多会话概念）。 */
async function resumeConversation(customerId: number): Promise<ConversationView> {
  try {
    const latest = await getLatestConversation(customerId)
    return await getConversation(latest.id)
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      const conversation = await createConversation(customerId)
      return { conversation, messages: [] }
    }
    throw err
  }
}

export default function ChatPage({ initialConversationId }: ChatPageProps) {
  const [customers, setCustomers] = useState<Customer[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [conversationId, setConversationId] = useState<number | null>(null)
  const [messages, setMessages] = useState<Bubble[]>([])
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [booting, setBooting] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const bootedKeyRef = useRef('')
  const switchSeqRef = useRef(0)
  const bottomRef = useRef<HTMLDivElement>(null)
  const chatRef = useRef<HTMLElement>(null)
  const abortRef = useRef<AbortController | null>(null)

  function applyConversation(view: ConversationView) {
    setSelectedId(view.conversation.customer_id)
    storeCustomerId(view.conversation.customer_id)
    setConversationId(view.conversation.id)
    setMessages(toBubbles(view.messages))
    replaceChatUrl(view.conversation.id)
  }

  // 首次进入与重试时解析会话。StrictMode 会重复执行 effect：key 守卫保证只启动一次，
  // 且不取消已启动的引导（若第二轮取消第一轮，首屏将永远停在加载中）。
  useEffect(() => {
    const bootKey = `${initialConversationId ?? ''}:${reloadKey}`
    if (bootedKeyRef.current === bootKey) return
    bootedKeyRef.current = bootKey

    void (async () => {
      try {
        const list = await listCustomers()
        setCustomers(list)
        setError('')

        if (list.length === 0) {
          setBooting(false)
          return
        }

        if (initialConversationId != null) {
          try {
            applyConversation(await getConversation(initialConversationId))
          } catch (err) {
            if (err instanceof ApiError && err.status === 404) {
              // 会话不存在：回到落地页重新定位。
              window.location.replace('/')
              return
            }
            setError(messageOf(err, '加载会话失败'))
          }
        } else {
          const stored = readStoredCustomerId()
          // 记住的顾客可能已不在种子数据中（例如库被重置），回落到第一位顾客。
          const customerId = stored != null && list.some((c) => c.id === stored) ? stored : list[0].id
          setSelectedId(customerId)
          storeCustomerId(customerId)
          applyConversation(await resumeConversation(customerId))
        }
        setBooting(false)
      } catch (err) {
        setError(messageOf(err, '加载顾客失败'))
        setBooting(false)
      }
    })()
  }, [initialConversationId, reloadKey])

  // 仅在用户已接近底部时自动滚动，避免打断向上翻阅。
  useEffect(() => {
    const el = chatRef.current
    if (!el) return
    const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 120
    if (nearBottom) bottomRef.current?.scrollIntoView({ block: 'end' })
  }, [messages])

  function settleLast(fallback: string, full?: string) {
    setMessages((prev) => {
      const next = [...prev]
      const last = next[next.length - 1]
      if (!last || last.role !== 'agent') return prev
      next[next.length - 1] = {
        ...last,
        streaming: false,
        content: full || last.content || fallback,
      }
      return next
    })
  }

  async function handleSend(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const text = input.trim()
    if (!text || conversationId == null || sending) return

    setInput('')
    setSending(true)
    setError('')
    setMessages((prev) => [
      ...prev,
      { role: 'customer', content: text },
      { role: 'agent', content: '', streaming: true },
    ])

    const controller = new AbortController()
    abortRef.current = controller

    try {
      const full = await sendMessage(
        conversationId,
        text,
        (delta) => {
          setMessages((prev) => {
            const next = [...prev]
            const last = next[next.length - 1]
            if (!last || last.role !== 'agent') return prev
            next[next.length - 1] = { ...last, content: last.content + delta }
            return next
          })
        },
        controller.signal,
      )
      settleLast('', full)
    } catch (err: unknown) {
      const aborted = err instanceof DOMException && err.name === 'AbortError'
      if (aborted) {
        setError('已取消本次回复')
        settleLast('（已取消本次回复）')
      } else {
        setError(messageOf(err, '消息发送失败'))
        settleLast('抱歉，消息处理失败，请稍后重试。')
      }
    } finally {
      abortRef.current = null
      setSending(false)
    }
  }

  function handleInputKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    // 中文输入法选词时的 Enter 不应提交表单。
    if (event.key === 'Enter' && (event.nativeEvent.isComposing || event.keyCode === 229)) {
      event.preventDefault()
    }
  }

  async function handleCustomerChange(nextId: number) {
    if (nextId === selectedId && conversationId != null) return
    // 快速连续切换时只接受最后一次结果，避免旧响应覆盖新身份。
    const seq = ++switchSeqRef.current
    setSelectedId(nextId)
    storeCustomerId(nextId)
    setMessages([])
    setConversationId(null)
    setError('')
    try {
      const view = await resumeConversation(nextId)
      if (seq !== switchSeqRef.current) return
      applyConversation(view)
    } catch (err) {
      if (seq !== switchSeqRef.current) return
      setError(messageOf(err, '切换顾客失败'))
    }
  }

  const canChat = conversationId != null && !booting && customers.length > 0

  return (
    <div className="app">
      <header className="topbar">
        <div>
          <h1>电商客服 Agent</h1>
          <p className="subtitle">询单 · 退款政策 · 仅退款（人工审批）</p>
        </div>
        <div className="topbar-actions">
          <a href="/console" className="nav-link">
            客服后台
          </a>
          <label className="identity">
            <span>当前顾客</span>
            <select
              value={selectedId ?? ''}
              onChange={(event) => void handleCustomerChange(Number(event.target.value))}
              disabled={sending || booting || customers.length === 0}
            >
              {customers.map((customer) => (
                <option key={customer.id} value={customer.id}>
                  {customer.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      </header>

      {error && <div className="banner error">{error}</div>}

      <main className="chat" ref={chatRef}>
        {booting && <p className="empty">正在加载顾客…</p>}
        {!booting && customers.length === 0 && (
          <div className="empty">
            <p>无法加载顾客，请确认后端已启动。</p>
            <button
              type="button"
              className="retry"
              onClick={() => {
                setBooting(true)
                setError('')
                setReloadKey((key) => key + 1)
              }}
            >
              重试
            </button>
          </div>
        )}
        {!booting && customers.length > 0 && messages.length === 0 && !error && (
          <p className="empty">正在为你接入客服…</p>
        )}
        {!booting && customers.length > 0 && conversationId == null && error && (
          <div className="empty">
            <p>无法加载会话。</p>
            <button
              type="button"
              className="retry"
              onClick={() => {
                setBooting(true)
                setError('')
                setReloadKey((key) => key + 1)
              }}
            >
              重试
            </button>
          </div>
        )}
        {messages.map((message, index) => (
          <div key={index} className={`bubble-row ${message.role}`}>
            <div className="avatar">{message.role === 'agent' ? 'AI' : '我'}</div>
            <div className={`bubble ${message.role}`}>
              {message.content}
              {message.streaming && message.content && <span className="cursor" />}
              {message.streaming && !message.content && <span className="typing">正在输入…</span>}
            </div>
          </div>
        ))}
        <div ref={bottomRef} />
      </main>

      <form className="composer" onSubmit={handleSend}>
        <input
          value={input}
          onChange={(event) => setInput(event.target.value)}
          onKeyDown={handleInputKeyDown}
          placeholder="例如：我的订单 ORD-1001 到哪了"
          disabled={!canChat}
        />
        <button type="submit" disabled={!canChat || sending || !input.trim()}>
          {sending ? '回复中…' : '发送'}
        </button>
        {sending && (
          <button type="button" className="cancel" onClick={() => abortRef.current?.abort()}>
            取消
          </button>
        )}
      </form>
      <p className="hint">演示数据：张小满名下 ORD-1001 为已支付订单，可用于退款演示。</p>
    </div>
  )
}
