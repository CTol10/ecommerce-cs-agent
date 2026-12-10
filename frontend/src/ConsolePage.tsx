import { useEffect, useRef, useState } from 'react'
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

type Decision = { id: number; action: 'approve' | 'reject' }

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
  const [deciding, setDeciding] = useState<Decision | null>(null)
  const [loading, setLoading] = useState(true)
  const [detailLoading, setDetailLoading] = useState(false)
  const [error, setError] = useState('')
  // 会话切换的请求序号：只接受最新一次请求的结果，避免慢响应覆盖新选择。
  const requestRef = useRef(0)

  useEffect(() => {
    let cancelled = false
    Promise.allSettled([listConversations(), listRefunds()]).then(([convResult, refundResult]) => {
      if (cancelled) return
      if (convResult.status === 'fulfilled') {
        const convs = convResult.value
        setConversations(convs)
        const first = convs[0]
        if (first) {
          const token = ++requestRef.current
          setSelectedId(first.id)
          setDetailLoading(true)
          getConversation(first.id)
            .then((data) => {
              if (!cancelled && token === requestRef.current) setMessages(data.messages)
            })
            .catch((err: unknown) => {
              if (!cancelled && token === requestRef.current) {
                setError(messageOf(err, '加载会话详情失败'))
              }
            })
            .finally(() => {
              if (!cancelled && token === requestRef.current) setDetailLoading(false)
            })
        }
      } else {
        setError(messageOf(convResult.reason, '加载会话列表失败'))
      }
      if (refundResult.status === 'fulfilled') {
        setRefunds(refundResult.value)
      } else {
        setError((prev) => prev || messageOf(refundResult.reason, '加载退款单失败'))
      }
      setLoading(false)
    })
    return () => {
      cancelled = true
    }
  }, [])

  async function selectConversation(id: number) {
    const token = ++requestRef.current
    setSelectedId(id)
    setMessages([])
    setDetailLoading(true)
    setError('')
    try {
      const data = await getConversation(id)
      if (token === requestRef.current) setMessages(data.messages)
    } catch (err: unknown) {
      if (token === requestRef.current) setError(messageOf(err, '加载会话详情失败'))
    } finally {
      if (token === requestRef.current) setDetailLoading(false)
    }
  }

  async function runDecision(
    id: number,
    action: Decision['action'],
    mutate: () => Promise<unknown>,
    failMessage: string,
  ) {
    setDeciding({ id, action })
    setError('')
    let succeeded = false
    try {
      try {
        await mutate()
        succeeded = true
      } catch (err: unknown) {
        setError(messageOf(err, failMessage))
      }
      try {
        setRefunds(await listRefunds())
      } catch {
        setError(
          succeeded
            ? '状态已更新，但刷新列表失败，请手动刷新'
            : '操作失败，且刷新退款单列表失败',
        )
      }
    } finally {
      setDeciding(null)
    }
  }

  function handleApprove(refundId: number) {
    void runDecision(
      refundId,
      'approve',
      () => approveRefund(refundId, agentName),
      '批准退款失败',
    )
  }

  function handleReject(refundId: number) {
    const reason = (rejectReasons[refundId] ?? '').trim()
    if (!reason) return
    void runDecision(
      refundId,
      'reject',
      () =>
        rejectRefund(refundId, agentName, reason).then((refund) => {
          setRejectReasons((prev) => ({ ...prev, [refundId]: '' }))
          return refund
        }),
      '驳回退款失败',
    )
  }

  const busy = deciding !== null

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
          {!detailLoading && selectedId == null && <p className="muted">选择左侧会话查看消息</p>}
          {!detailLoading && selectedId != null && messages.length === 0 && (
            <p className="muted">暂无消息</p>
          )}
          <div className="console-messages">
            {messages.map((message) => (
              <div key={message.id} className={`console-msg ${message.role}`}>
                <span className="msg-role">
                  {message.role === 'customer'
                    ? '顾客'
                    : message.role === 'agent'
                      ? 'Agent'
                      : '系统'}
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
                  disabled={busy}
                  onClick={() => handleApprove(refund.id)}
                >
                  {deciding?.id === refund.id && deciding.action === 'approve'
                    ? '处理中…'
                    : '批准'}
                </button>
                <input
                  value={rejectReasons[refund.id] ?? ''}
                  onChange={(event) =>
                    setRejectReasons((prev) => ({ ...prev, [refund.id]: event.target.value }))
                  }
                  placeholder="驳回理由"
                  disabled={busy}
                />
                <button
                  type="button"
                  className="reject"
                  disabled={busy || !(rejectReasons[refund.id] ?? '').trim()}
                  onClick={() => handleReject(refund.id)}
                >
                  {deciding?.id === refund.id && deciding.action === 'reject'
                    ? '处理中…'
                    : '驳回'}
                </button>
              </div>
            )}
          </div>
        ))}
      </section>
    </div>
  )
}
