import { useEffect, useState } from 'react'
import {
  approveRefund,
  getConversation,
  listConversations,
  listRefunds,
  rejectRefund,
  type ApiMessage,
  type Conversation,
  type Refund,
} from './api'

const agentName = '客服-01'

const statusLabels: Record<string, string> = {
  pending_approval: '待审批',
  approved: '已批准',
  rejected: '已驳回',
}

function formatTime(value?: string | null): string {
  if (!value) return '—'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

function messageOf(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback
}

export default function ConsolePage() {
  const [conversations, setConversations] = useState<Conversation[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [messages, setMessages] = useState<ApiMessage[]>([])
  const [refunds, setRefunds] = useState<Refund[]>([])
  const [rejectReasons, setRejectReasons] = useState<Record<number, string>>({})
  const [deciding, setDeciding] = useState<number | null>(null)
  const [loading, setLoading] = useState(true)
  const [detailLoading, setDetailLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    Promise.all([listConversations(), listRefunds()])
      .then(([convs, refundList]) => {
        if (cancelled) return
        setConversations(convs)
        setRefunds(refundList)
        setLoading(false)
        const first = convs[0]
        if (!first) return
        setSelectedId(first.id)
        setDetailLoading(true)
        getConversation(first.id)
          .then((data) => {
            if (!cancelled) setMessages(data.messages)
          })
          .catch((err: unknown) => {
            if (!cancelled) setError(messageOf(err, '加载会话详情失败'))
          })
          .finally(() => {
            if (!cancelled) setDetailLoading(false)
          })
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(messageOf(err, '加载客服后台失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  async function selectConversation(id: number) {
    setSelectedId(id)
    setDetailLoading(true)
    setError('')
    try {
      const data = await getConversation(id)
      setMessages(data.messages)
    } catch (err: unknown) {
      setError(messageOf(err, '加载会话详情失败'))
    } finally {
      setDetailLoading(false)
    }
  }

  async function refreshRefunds() {
    setRefunds(await listRefunds())
  }

  async function handleApprove(refundId: number) {
    setDeciding(refundId)
    setError('')
    try {
      await approveRefund(refundId, agentName)
      await refreshRefunds()
    } catch (err: unknown) {
      setError(messageOf(err, '批准退款失败'))
    } finally {
      setDeciding(null)
    }
  }

  async function handleReject(refundId: number) {
    const reason = (rejectReasons[refundId] ?? '').trim()
    if (!reason) return
    setDeciding(refundId)
    setError('')
    try {
      await rejectRefund(refundId, agentName, reason)
      setRejectReasons((prev) => ({ ...prev, [refundId]: '' }))
      await refreshRefunds()
    } catch (err: unknown) {
      setError(messageOf(err, '驳回退款失败'))
    } finally {
      setDeciding(null)
    }
  }

  return (
    <div className="console-page">
      <header className="console-header">
        <div>
          <h1>客服后台</h1>
          <p className="subtitle">会话查看 · 退款单人工审批</p>
        </div>
        <a href="/" className="nav-link">
          ← 返回顾客端
        </a>
      </header>

      {error && <div className="banner error">{error}</div>}

      <div className="console-grid">
        <section className="panel">
          <h2>会话列表</h2>
          {loading && <p className="muted">加载中…</p>}
          {!loading && conversations.length === 0 && <p className="muted">暂无会话</p>}
          <ul className="conv-list">
            {conversations.map((conv) => (
              <li key={conv.id}>
                <button
                  type="button"
                  className={`conv-item ${conv.id === selectedId ? 'active' : ''}`}
                  onClick={() => void selectConversation(conv.id)}
                >
                  <span className="conv-name">{conv.customer_name}</span>
                  <span className="muted">
                    会话 #{conv.id} · {formatTime(conv.created_at)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>

        <section className="panel">
          <h2>会话详情</h2>
          {detailLoading && <p className="muted">加载中…</p>}
          {!detailLoading && messages.length === 0 && <p className="muted">选择左侧会话查看消息</p>}
          <div className="console-messages">
            {messages.map((message) => (
              <div key={message.id} className={`console-msg ${message.role}`}>
                <span className="msg-role">
                  {message.role === 'customer' ? '顾客' : message.role === 'agent' ? '客服' : '系统'}
                </span>
                <span>{message.content}</span>
              </div>
            ))}
          </div>
        </section>
      </div>

      <section className="panel refunds">
        <h2>退款单</h2>
        {!loading && refunds.length === 0 && <p className="muted">暂无退款单</p>}
        {refunds.map((refund) => (
          <div key={refund.id} className="refund-row">
            <div className="refund-main">
              <div className="refund-title">
                <strong>
                  #{refund.id} · {refund.order_no ?? `订单 ${refund.order_id}`}
                </strong>
                <span className={`badge ${refund.status}`}>{statusLabels[refund.status]}</span>
              </div>
              <p className="muted">
                {refund.customer_name ?? `顾客 ${refund.customer_id}`} · 退款理由：{refund.reason}
              </p>
              <p className="muted">
                申请时间：{formatTime(refund.created_at)}
                {refund.status !== 'pending_approval' && (
                  <>
                    {' '}
                    · 审批人：{refund.decided_by || '—'} · {formatTime(refund.decided_at)}
                    {refund.reject_reason && ` · 驳回理由：${refund.reject_reason}`}
                  </>
                )}
              </p>
            </div>

            {refund.status === 'pending_approval' && (
              <div className="refund-actions">
                <button
                  type="button"
                  className="approve"
                  disabled={deciding === refund.id}
                  onClick={() => void handleApprove(refund.id)}
                >
                  {deciding === refund.id ? '处理中…' : '批准'}
                </button>
                <input
                  value={rejectReasons[refund.id] ?? ''}
                  onChange={(event) =>
                    setRejectReasons((prev) => ({ ...prev, [refund.id]: event.target.value }))
                  }
                  placeholder="驳回理由"
                />
                <button
                  type="button"
                  className="reject"
                  disabled={deciding === refund.id || !(rejectReasons[refund.id] ?? '').trim()}
                  onClick={() => void handleReject(refund.id)}
                >
                  驳回
                </button>
              </div>
            )}
          </div>
        ))}
      </section>
    </div>
  )
}
