package service

import (
	"context"
	"log"
	"strings"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Chat 处理 AI 问答主入口：
// 1) 参数校验；
// 2) 查询业务事实快照；
// 3) 调用 Eino Agent（失败则降级到本地保底回复）；
// 4) 持久化问答历史。
func (s *AIChatService) Chat(ctx context.Context, req *recruitpb.AIChatRequest) (*recruitpb.AIChatResponse, error) {
	question := strings.TrimSpace(req.Question)
	if req.HrId <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid hr id")
	}
	if question == "" {
		return nil, status.Error(codes.InvalidArgument, "question is required")
	}

	facts, err := s.buildRecruitFacts(ctx, req.HrId)
	if err != nil {
		return nil, status.Error(codes.Internal, "query recruit data failed")
	}

	answer := s.fallbackAnswer(facts)
	if (s.aiConf.Provider == "bailian" || s.aiConf.Provider == "openai") && s.aiConf.APIKey != "" {
		if aiAnswer, askErr := s.askEinoWithAgent(ctx, req.HrId, question, facts); askErr == nil && strings.TrimSpace(aiAnswer) != "" {
			answer = aiAnswer
		} else {
			log.Printf("ai fallback used: hr_id=%d ask_err=%v ai_answer_len=%d", req.HrId, askErr, len(strings.TrimSpace(aiAnswer)))
		}
	} else {
		log.Printf("ai fallback used: hr_id=%d reason=model_unavailable provider=%s api_key_set=%v", req.HrId, s.aiConf.Provider, s.aiConf.APIKey != "")
	}

	if err := s.saveMessage(ctx, req.HrId, "user", question); err != nil {
		return nil, status.Error(codes.Internal, "save question failed")
	}
	if err := s.saveMessage(ctx, req.HrId, "assistant", answer); err != nil {
		return nil, status.Error(codes.Internal, "save answer failed")
	}

	return &recruitpb.AIChatResponse{Answer: answer}, nil
}

// ListHistory 查询 HR 的历史对话记录。
func (s *AIChatService) ListHistory(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.AIChatHistoryResponse, error) {
	var messages []model.AIChatMessage
	err := s.db.WithContext(ctx).
		Where(&model.AIChatMessage{HRID: req.UserId}).
		Order("id ASC").
		Limit(100).
		Find(&messages).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "query chat history failed")
	}

	result := make([]*recruitpb.AIChatMessage, 0, len(messages))
	for _, msg := range messages {
		result = append(result, &recruitpb.AIChatMessage{
			Id:        msg.ID,
			HrId:      msg.HRID,
			Role:      msg.Role,
			Content:   msg.Content,
			CreatedAt: formatTime(msg.CreatedAt),
		})
	}
	return &recruitpb.AIChatHistoryResponse{Messages: result}, nil
}

// saveMessage 把一条对话消息写入数据库。
func (s *AIChatService) saveMessage(ctx context.Context, hrID int64, role, content string) error {
	return s.db.WithContext(ctx).Create(&model.AIChatMessage{
		HRID:    hrID,
		Role:    role,
		Content: content,
	}).Error
}

// fallbackAnswer 在模型不可用或推理失败时返回“系统事实摘要”。
func (s *AIChatService) fallbackAnswer(facts recruitFacts) string {
	return "AI本轮未返回可用结论，先返回系统真实数据摘要：\n" + facts.Text
}
