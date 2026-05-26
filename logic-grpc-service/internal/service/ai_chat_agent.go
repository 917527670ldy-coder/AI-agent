package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

// askEinoWithAgent 调用 Eino ReAct Agent 完成问答：
// - 模型负责理解问题与决定是否调用工具；
// - 工具返回真实业务数据；
// - Agent 汇总工具结果后产出最终自然语言回答。
func (s *AIChatService) askEinoWithAgent(ctx context.Context, hrID int64, question string, facts recruitFacts) (string, error) {
	baseURL := s.aiConf.BaseURL
	if baseURL == "" && s.aiConf.Provider == "bailian" {
		baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}

	chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:  s.aiConf.APIKey,
		Model:   s.aiConf.Model,
		BaseURL: baseURL,
	})
	if err != nil {
		return "", err
	}

	tools, err := s.buildRecruitTools(ctx, hrID)
	if err != nil {
		return "", err
	}

	agent, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: chatModel,
		ToolsConfig: compose.ToolsNodeConfig{
			Tools: tools,
		},
		MessageModifier: func(_ context.Context, input []*schema.Message) []*schema.Message {
			sys := schema.SystemMessage("你是招聘系统AI助手。必须基于工具返回的真实数据回答，禁止编造。规则：1) 涉及候选人简历内容、项目经历、技能细节、匹配理由、亮点分析时，必须先调用 retrieve_rag_evidence，再给出最终分析结论；2) 涉及候选人筛选/名单时优先调用 search_candidates；3) 涉及总览统计调用 get_recruit_overview。")
			prefill := schema.SystemMessage(fmt.Sprintf("以下是当前HR基础数据快照，仅用于粗粒度参考。凡是问到‘某候选人简历里有什么/项目亮点/匹配证据’等细节时，不可直接下结论，必须调用 retrieve_rag_evidence。\n%s", facts.Text))
			return append([]*schema.Message{sys, prefill}, input...)
		},
		MaxStep: 8,
	})
	if err != nil {
		return "", err
	}

	resp, err := agent.Generate(ctx, []*schema.Message{schema.UserMessage(question)})
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", nil
	}

	content := strings.TrimSpace(resp.Content)
	if looksLikeRawRAGEvidence(content) {
		summary, sumErr := s.summarizeRAGEvidence(ctx, chatModel, question, content)
		if sumErr == nil && strings.TrimSpace(summary) != "" {
			return summary, nil
		}
	}
	return content, nil
}
