package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"ecommerce-cs-agent/backend/internal/store"
)

var (
	// ErrEmptyMessage 表示顾客消息为空。
	ErrEmptyMessage = errors.New("agent: empty message")
	// ErrNoReply 表示模型在步数上限内没有产出任何文本。
	ErrNoReply = errors.New("agent: no reply produced")
)

// Service 编排一次对话：持久化消息、调用 LLM、执行工具并流式输出。
type Service struct {
	repo     *store.Store
	client   LLMClient
	tools    []Tool
	exec     map[string]toolFunc
	maxSteps int
}

// NewService 创建 Agent 服务。
func NewService(repo *store.Store, client LLMClient) *Service {
	return &Service{
		repo:     repo,
		client:   client,
		tools:    toolDefinitions(),
		exec:     newToolset(repo),
		maxSteps: 5,
	}
}

// Handle 处理一条顾客消息，通过 emit 逐片输出回复，返回完整回复文本。
// 顾客消息与 Agent 回复均会持久化到会话。
func (s *Service) Handle(ctx context.Context, conversationID int64, userText string, emit func(string) error) (string, error) {
	if strings.TrimSpace(userText) == "" {
		return "", ErrEmptyMessage
	}
	conv, err := s.repo.GetConversation(ctx, conversationID)
	if err != nil {
		return "", err
	}
	if _, err := s.repo.AddMessage(ctx, conversationID, store.RoleCustomer, userText); err != nil {
		return "", err
	}
	history, err := s.repo.ListMessages(ctx, conversationID)
	if err != nil {
		return "", err
	}
	customerMessages := customerTexts(history)

	target, err := s.repo.GetConversationTarget(ctx, conversationID)
	if err != nil {
		return "", err
	}
	if target, err = applyPendingTarget(ctx, s.repo, conversationID, userText, target); err != nil {
		return "", err
	}

	messages := make([]Message, 0, len(history)+1)
	messages = append(messages, Message{Role: RoleSystem, Content: systemPrompt(conv, target.OrderNo)})
	for _, m := range history {
		messages = append(messages, Message{Role: chatRole(m.Role), Content: m.Content})
	}

	var reply strings.Builder
	executedTools := false
	lastToolResult := ""
	for step := 0; step < s.maxSteps; step++ {
		stream, err := s.client.Chat(ctx, messages, s.tools)
		if err != nil {
			s.persistPartial(conversationID, reply.String())
			return reply.String(), err
		}

		var content strings.Builder
		var calls []ToolCall
		for {
			chunk, recvErr := stream.Recv()
			if errors.Is(recvErr, io.EOF) {
				break
			}
			if recvErr != nil {
				_ = stream.Close()
				s.persistPartial(conversationID, reply.String())
				return reply.String(), recvErr
			}
			if chunk.Content != "" {
				content.WriteString(chunk.Content)
				reply.WriteString(chunk.Content)
				if emit != nil {
					if err := emit(chunk.Content); err != nil {
						_ = stream.Close()
						s.persistPartial(conversationID, reply.String())
						return reply.String(), err
					}
				}
			}
			calls = append(calls, chunk.ToolCalls...)
		}
		_ = stream.Close()

		if len(calls) == 0 {
			break
		}
		executedTools = true
		messages = append(messages, Message{Role: RoleAssistant, Content: content.String(), ToolCalls: calls})
		for _, call := range calls {
			result := s.runTool(ctx, conv, customerMessages, call)
			lastToolResult = result
			messages = append(messages, Message{
				Role:       RoleTool,
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    result,
			})
		}
	}

	if reply.Len() == 0 {
		// 工具可能已执行（例如退款单已创建）；不能对顾客谎报失败。
		if !executedTools {
			return "", ErrNoReply
		}
		fallback := "已为您处理，请稍候查看结果。"
		if toolResultFailed(lastToolResult) {
			fallback = "抱歉，暂时无法完成您的请求，请稍后再试。"
		}
		reply.WriteString(fallback)
		if emit != nil {
			if err := emit(fallback); err != nil {
				return reply.String(), err
			}
		}
	}
	if _, err := s.repo.AddMessage(ctx, conversationID, store.RoleAgent, reply.String()); err != nil {
		return reply.String(), err
	}
	return reply.String(), nil
}

// toolResultFailed 判断工具输出是否表示失败（工具统一用 {"error": "..."} 表示错误）。
func toolResultFailed(result string) bool {
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		return true
	}
	return payload.Error != ""
}

// persistPartial 在流式输出中断（客户端断开/超时）时落库已生成的部分回复，
// 避免会话里只有顾客消息而没有回答。
func (s *Service) persistPartial(conversationID int64, text string) {
	if text == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = s.repo.AddMessage(ctx, conversationID, store.RoleAgent, text)
}

func (s *Service) runTool(ctx context.Context, conv store.Conversation, customerMessages []string, call ToolCall) string {
	fn, ok := s.exec[call.Name]
	if !ok {
		return errorJSON("未知工具：" + call.Name)
	}
	args := call.Arguments
	if strings.TrimSpace(args) == "" {
		args = "{}"
	}
	return fn(ctx, toolContext{
		CustomerID:       conv.CustomerID,
		ConversationID:   conv.ID,
		CustomerMessages: customerMessages,
	}, json.RawMessage(args))
}

func chatRole(role store.MessageRole) string {
	switch role {
	case store.RoleCustomer:
		return RoleUser
	case store.RoleAgent:
		return RoleAssistant
	default:
		return RoleSystem
	}
}

func systemPrompt(conv store.Conversation, targetOrderNo string) string {
	target := "未设定"
	if targetOrderNo != "" {
		target = targetOrderNo
	}
	return fmt.Sprintf(`你是电商店铺的客服 Agent，只处理询单与仅退款：
- 询单：订单状态与明细、商品价格/库存/规格、退款政策。
- 退款：仅「已支付且未发货」订单可全额退款；不支持部分退款与退货退款。
- 退款必须经人工审批，不得承诺即时到账。
- 不索取或输出支付凭证、银行卡等敏感信息。
- 用简洁、友好的中文回答。
当前顾客：%s（ID %d）。
当前聚焦订单：%s。
- 退款只能针对当前聚焦订单。顾客点名订单号时，可直接通过 set_refund_target 设定聚焦订单；顾客只说「最贵的/那个」时，通过 set_refund_target 提出候选聚焦订单（顾客确认后才生效），并在回复中写出订单号、金额与状态。
- 聚焦订单变更：若当前聚焦订单不可退、需要改退其它订单，必须先调用 set_refund_target 发起切换，并等待顾客明确确认；不得在同一轮直接退其它订单，也不得替顾客假设确认。
- 如果你在回复中建议顾客改退另一笔订单，必须先在本轮调用 set_refund_target 登记该订单；回复中请顾客确认的订单，必须与登记的候选订单一致。
- 退款提交前，回复中必须明确写出当前聚焦订单号与金额。`, conv.CustomerName, conv.CustomerID, target)
}
