import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createConversation, listCustomers, sendMessage, type Customer } from './api'

interface Bubble {
  role: 'customer' | 'agent'
  content: string
  streaming?: boolean
}

const greeting = '您好，我是您的专属客服。可以帮您查询订单、商品信息、退款政策，或提交仅退款申请。'

export default function ChatPage() {
  const [customers, setCustomers] = useState<Customer[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [conversationId, setConversationId] = useState<number | null>(null)
  const [messages, setMessages] = useState<Bubble[]>([])
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const bottomRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    listCustomers()
      .then((list) => {
        setCustomers(list)
        if (list.length > 0) setSelectedId(list[0].id)
      })
      .catch((err: unknown) => setError(err instanceof Error ? err.message : '加载顾客失败'))
  }, [])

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
        if (!cancelled) setError(err instanceof Error ? err.message : '创建会话失败')
      })
    return () => {
      cancelled = true
    }
  }, [selectedId])

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: 'end' })
  }, [messages])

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

    try {
      await sendMessage(conversationId, text, (delta) => {
        setMessages((prev) => {
          const next = [...prev]
          const last = next[next.length - 1]
          if (!last || last.role !== 'agent') return prev
          next[next.length - 1] = { ...last, content: last.content + delta }
          return next
        })
      })
      finishStreaming()
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : '消息发送失败')
      setMessages((prev) => {
        const next = [...prev]
        const last = next[next.length - 1]
        if (last && last.role === 'agent' && last.streaming) {
          next[next.length - 1] = {
            ...last,
            streaming: false,
            content: last.content || '抱歉，消息处理失败，请稍后重试。',
          }
        }
        return next
      })
    } finally {
      setSending(false)
    }
  }

  function handleCustomerChange(nextId: number) {
    setSelectedId(nextId)
    setMessages([])
    setConversationId(null)
    setError('')
  }

  function finishStreaming() {
    setMessages((prev) => {
      const next = [...prev]
      const last = next[next.length - 1]
      if (last && last.role === 'agent') {
        next[next.length - 1] = { ...last, streaming: false }
      }
      return next
    })
  }

  return (
    <div className="app">
      <header className="topbar">
        <div>
          <h1>电商客服 Agent</h1>
          <p className="subtitle">询单 · 退款政策 · 仅退款（人工审批）</p>
        </div>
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
      </header>

      {error && <div className="banner error">{error}</div>}

      <main className="chat">
        {messages.length === 0 && <p className="empty">正在为你接入客服…</p>}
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
          placeholder="例如：我的订单 ORD-1001 到哪了"
          disabled={conversationId == null || sending}
        />
        <button type="submit" disabled={conversationId == null || sending || !input.trim()}>
          {sending ? '回复中…' : '发送'}
        </button>
      </form>
      <p className="hint">演示数据：张小满名下 ORD-1001 为已支付订单，可用于退款演示。</p>
    </div>
  )
}
