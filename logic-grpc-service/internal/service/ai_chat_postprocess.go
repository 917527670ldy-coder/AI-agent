package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/schema"
)

func looksLikeRawRAGEvidence(text string) bool {
	if text == "" {
		return false
	}
	return strings.Contains(text, "RAG检索候选证据(TopK)") ||
		(strings.Contains(text, "score=") && strings.Contains(text, "1)"))
}

func (s *AIChatService) summarizeRAGEvidence(ctx context.Context, chatModel *openai.ChatModel, question, evidence string) (string, error) {
	messages := []*schema.Message{
		schema.SystemMessage("你是招聘分析助手。请基于给定RAG证据生成最终分析结论。要求：1) 先给3-5条核心结论；2) 再给‘证据出处’简表；3) 不要输出原始score列表；4) 若证据不足要明确说明不足点。"),
		schema.UserMessage(fmt.Sprintf("用户问题：%s\n\nRAG证据：\n%s", question, evidence)),
	}
	resp, err := chatModel.Generate(ctx, messages)
	if err != nil || resp == nil {
		return "", err
	}
	return strings.TrimSpace(resp.Content), nil
}
