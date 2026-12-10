import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { createConversation, listCustomers, sendMessage, type Customer } from './api'

interface Bubble {
  role: 'customer' | 'agent'
  content: string
  streaming?: boolean
}

const greeting = '您好，我是您的专属客服。可以帮您查询订单、商品信息、退款政策，或提交仅退款申请。'

function messageOf(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback
}

export default function ChatPage() {
  const [customers, setCustomers] = useState<Customer[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [conversationId, setConversationId] = useState<number | null>(null)
  const [messages, setMessages] = useState<Bubble[]>([])
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [booting, setBooting] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const bottomRef = useRef<HTMLDivElement>(null)
  const chatRef = useRef<HTMLElement>(null)
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    let cancelled = false
    listCustomers()
      .then((list) => {
        if (cancelled) return
        setCustomers(list)
        if (list.length > 0) setSelectedId(list[0].id)
        setError('')
        setBooting(false)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(messageOf(err, '加载顾客失败'))
        setBooting(false)
      })
    return () => {
      cancelled = true
    }
  }, [reloadKey])

  useEffect(() => {
    if (selectedId == null) return
    let cancelled = false
    createConversation(selectedId)
      .then((conv) => {
        if (cancelled) return
        setConversationId(conv.id)
        setMessages([{ role: 'agent', content: greeting }])
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(messageOf(err, '创建会话失败'))
      })
    return () => {
      cancelled = true
    }
  }, [selectedId])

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

  function handleCustomerChange(nextId: number) {
    setSelectedId(nextId)
    setMessages([])
    setConversationId(null)
    setError('')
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
              onChange={(event) => handleCustomerChange(Number(event.target.value))}
              disabled={sending || customers.length === 0}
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
        {!booting && customers.length > 0 && messages.length === 0 && (
          <p className="empty">正在为你接入客服…</p>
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
