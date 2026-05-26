package service

import (
	"logic-grpc-service/internal/config"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/storage"

	"gorm.io/gorm"
)

type AIChatService struct {
	recruitpb.UnimplementedAIChatServiceServer
	db     *gorm.DB
	aiConf config.AIConfig
	oss    *storage.OSSStorage
}

// NewAIChatService 创建 AI 对话服务实例。
// 这里注入数据库、AI 配置、OSS 存储，供后续聊天与 RAG 检索使用。
func NewAIChatService(db *gorm.DB, aiConf config.AIConfig, oss *storage.OSSStorage) *AIChatService {
	return &AIChatService{db: db, aiConf: aiConf, oss: oss}
}

// recruitFacts 是“招聘事实快照”，用于：
// 1) 无模型时提供保底回复；
// 2) 作为 Agent 的基础上下文，辅助工具决策。
type recruitFacts struct {
	Text             string
	JobCount         int
	ApplicationCount int
	InterviewCount   int
	StatusCount      map[string]int
	EducationCount   map[string]int
	Candidates       []candidateFact
}

// candidateFact 是单个候选人的结构化摘要信息。
type candidateFact struct {
	Name      string
	JobTitle  string
	Status    string
	School    string
	Education string
	Skills    string
	Phone     string
	Email     string
}
