package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"unicode/utf8"

	"ecommerce-cs-agent/backend/internal/store"
)

// orderNoPattern 匹配订单号，mock 与聚焦订单守卫共用。
var orderNoPattern = regexp.MustCompile(`(?i)ORD-\d+`)

// maxAffirmativeRunes 是肯定语的宽松长度上限，避免把长段叙述误判为确认。
const maxAffirmativeRunes = 60

// customerTexts 只保留顾客自己的消息，排除 agent/system 的自述。
func customerTexts(history []store.Message) []string {
	out := make([]string, 0, len(history))
	for _, m := range history {
		if m.Role == store.RoleCustomer {
			out = append(out, m.Content)
		}
	}
	return out
}

// orderMentioned 报告订单号是否出现在给定文本中（大小写不敏感）。
func orderMentioned(texts []string, orderNo string) bool {
	orderNo = strings.ToUpper(strings.TrimSpace(orderNo))
	if orderNo == "" {
		return false
	}
	for _, text := range texts {
		if strings.Contains(strings.ToUpper(text), orderNo) {
			return true
		}
	}
	return false
}

// isAffirmative 判断顾客消息是否是明确的肯定语。
// 否定词与疑问/转折词优先；单字肯定语要求整句匹配，多字肯定语要求出现在句首。
// 这样既能接受「确认将退款对象切换到 ORD-1001」这类长确认，也不会把
// 「那你帮我进行退款申请吧」里的「行」误判为确认。
func isAffirmative(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	t = strings.Trim(t, "。！!？?，,、~ 　")
	if t == "" || utf8.RuneCountInString(t) > maxAffirmativeRunes {
		return false
	}
	for _, neg := range []string{"不", "别", "取消", "算了"} {
		if strings.Contains(t, neg) {
			return false
		}
	}
	for _, hedge := range []string{
		"？", "?", "吗", "但是", "不过", "可是", "先问", "想问", "问一下",
		"一下", "多久", "什么时候", "怎么",
	} {
		if strings.Contains(t, hedge) {
			return false
		}
	}
	for _, single := range []string{"好", "行", "是", "对", "嗯"} {
		if t == single {
			return true
		}
	}
	for _, yes := range []string{
		"确认", "确定", "可以", "好的", "好吧", "行吧", "同意", "没问题",
		"是的", "对的", "没错", "就这个", "就它", "这个吧", "退吧", "ok", "yes",
	} {
		if strings.HasPrefix(t, yes) {
			return true
		}
	}
	return false
}

// looksLikeQuestion 用于区分「顾客点名要退」与「顾客只是在问这笔订单」。
func looksLikeQuestion(text string) bool {
	for _, cue := range []string{"?", "？", "吗", "什么", "怎么", "哪", "多久", "是否", "是不是"} {
		if strings.Contains(text, cue) {
			return true
		}
	}
	return false
}

// mentionsOtherOrder 报告消息中是否出现了与 orderNo 不同的订单号。
// 用于避免顾客在确认时点名另一笔订单，却被当成对当前候选的确认。
func mentionsOtherOrder(text, orderNo string) bool {
	for _, mentioned := range orderNoPattern.FindAllString(text, -1) {
		if !strings.EqualFold(mentioned, orderNo) {
			return true
		}
	}
	return false
}

// lastCustomerMessage 返回本轮（最后一条）顾客消息。
func lastCustomerMessage(texts []string) string {
	if len(texts) == 0 {
		return ""
	}
	return texts[len(texts)-1]
}

// checkRefundTarget 在创建退款单前校验订单与当前聚焦订单一致。
// 返回非 nil 表示拒绝，错误文案会作为工具结果回传给模型。
//
// 兼容路径：尚无聚焦订单、但顾客本轮消息点名该订单号时自动设定并放行；
// 只看本轮，避免历史询单记录被当成退款授权。
func checkRefundTarget(ctx context.Context, repo *store.Store, tc toolContext, orderNo string) error {
	target, err := repo.GetConversationTarget(ctx, tc.ConversationID)
	if err != nil {
		return errors.New("读取聚焦订单失败，请稍后重试")
	}

	allowed := target.OrderNo == orderNo
	if target.OrderNo == "" && orderMentioned([]string{lastCustomerMessage(tc.CustomerMessages)}, orderNo) {
		if err := repo.SaveConversationTarget(ctx, tc.ConversationID, orderNo, ""); err != nil {
			return errors.New("保存聚焦订单失败，请稍后重试")
		}
		log.Printf("agent: target auto-set conversation=%d order=%s", tc.ConversationID, orderNo)
		target.OrderNo = orderNo
		allowed = true
	}
	log.Printf("agent: refund attempt conversation=%d customer=%d order=%s target=%s allowed=%t",
		tc.ConversationID, tc.CustomerID, orderNo, target.OrderNo, allowed)

	if allowed {
		return nil
	}
	if target.OrderNo == "" {
		return errors.New("尚未确定聚焦订单。请先确认顾客要退哪一笔订单，并调用 set_refund_target。")
	}
	return fmt.Errorf(
		"当前聚焦订单是 %s，不能对 %s 创建退款单。如需改退，请先调用 set_refund_target 发起切换并取得顾客确认。",
		target.OrderNo, orderNo)
}

// applyPendingTarget 在进入 LLM 前处理「待确认切换」：
// 顾客明确肯定则生效，其它任何回复都让提案过期。
func applyPendingTarget(ctx context.Context, repo *store.Store, conversationID int64, userText string, target store.ConversationTarget) (store.ConversationTarget, error) {
	if target.PendingOrderNo == "" {
		return target, nil
	}
	// 顾客点名了另一笔订单：当前候选作废，交给模型按显式切换处理。
	if mentionsOtherOrder(userText, target.PendingOrderNo) {
		if err := repo.SaveConversationTarget(ctx, conversationID, target.OrderNo, ""); err != nil {
			return target, fmt.Errorf("expire conversation target: %w", err)
		}
		log.Printf("agent: target pending expired conversation=%d order=%s reason=other-order", conversationID, target.PendingOrderNo)
		target.PendingOrderNo = ""
		return target, nil
	}
	if isAffirmative(userText) {
		if err := repo.SaveConversationTarget(ctx, conversationID, target.PendingOrderNo, ""); err != nil {
			return target, fmt.Errorf("confirm conversation target: %w", err)
		}
		log.Printf("agent: target confirmed conversation=%d order=%s", conversationID, target.PendingOrderNo)
		target.OrderNo = target.PendingOrderNo
		target.PendingOrderNo = ""
		return target, nil
	}
	if err := repo.SaveConversationTarget(ctx, conversationID, target.OrderNo, ""); err != nil {
		return target, fmt.Errorf("expire conversation target: %w", err)
	}
	log.Printf("agent: target pending expired conversation=%d order=%s", conversationID, target.PendingOrderNo)
	target.PendingOrderNo = ""
	return target, nil
}

// decodeTargetArgs 解析 set_refund_target 的参数。
func decodeTargetArgs(args json.RawMessage) (string, error) {
	var in struct {
		OrderNo string `json:"order_no"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("参数格式错误")
	}
	orderNo := strings.ToUpper(strings.TrimSpace(in.OrderNo))
	if orderNo == "" {
		return "", fmt.Errorf("缺少订单号")
	}
	return orderNo, nil
}
