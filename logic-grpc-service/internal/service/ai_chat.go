package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"logic-grpc-service/internal/config"
	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/storage"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/schema"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type AIChatService struct {
	recruitpb.UnimplementedAIChatServiceServer
	db     *gorm.DB
	aiConf config.AIConfig
	oss    *storage.OSSStorage
}

// NewAIChatService 创建 AI 对话服务，注入数据库和大模型配置。
func NewAIChatService(db *gorm.DB, aiConf config.AIConfig, oss *storage.OSSStorage) *AIChatService {
	return &AIChatService{db: db, aiConf: aiConf, oss: oss}
}

// Chat 根据当前 HR 的真实招聘数据回答自然语言问题，并保存问答历史。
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
	if ragCtx, ragErr := s.maybeBuildRAGContext(ctx, req.HrId, question); ragErr == nil && strings.TrimSpace(ragCtx) != "" {
		facts.Text = facts.Text + "\n\n" + ragCtx
	}

	answer := s.fallbackAnswer(question, facts)
	if (s.aiConf.Provider == "bailian" || s.aiConf.Provider == "openai") && s.aiConf.APIKey != "" {
		if aiAnswer, err := s.askEino(ctx, question, facts); err == nil && strings.TrimSpace(aiAnswer) != "" {
			answer = aiAnswer
		}
	}

	if err := s.saveMessage(ctx, req.HrId, "user", question); err != nil {
		return nil, status.Error(codes.Internal, "save question failed")
	}
	if err := s.saveMessage(ctx, req.HrId, "assistant", answer); err != nil {
		return nil, status.Error(codes.Internal, "save answer failed")
	}

	return &recruitpb.AIChatResponse{Answer: answer}, nil
}

// ListHistory 查询当前 HR 最近的 AI 对话历史。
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

// askEino 使用 Eino 创建大模型 ChatModel，并把真实业务数据作为上下文发送给模型。
func (s *AIChatService) askEino(ctx context.Context, question string, facts recruitFacts) (string, error) {
	baseURL := s.aiConf.BaseURL
	if baseURL == "" && s.aiConf.Provider == "bailian" {
		baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}

	cfg := &openai.ChatModelConfig{
		APIKey:  s.aiConf.APIKey,
		Model:   s.aiConf.Model,
		BaseURL: baseURL,
	}

	chatModel, err := openai.NewChatModel(ctx, cfg)
	if err != nil {
		return "", err
	}

	messages := []*schema.Message{
		schema.SystemMessage("你是智能招聘系统里的 HR 助手。只能根据系统提供的真实招聘数据回答，不要编造候选人、岗位或数量。回答要简洁、清楚、适合 HR 阅读。"),
		schema.UserMessage(fmt.Sprintf("系统真实数据：\n%s\n\nHR 问题：%s", facts.Text, question)),
	}
	resp, err := chatModel.Generate(ctx, messages)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// saveMessage 把 HR 提问或 AI 回答保存到数据库，方便刷新后继续查看。
func (s *AIChatService) saveMessage(ctx context.Context, hrID int64, role, content string) error {
	return s.db.WithContext(ctx).Create(&model.AIChatMessage{
		HRID:    hrID,
		Role:    role,
		Content: content,
	}).Error
}

type recruitFacts struct {
	Text             string
	JobCount         int
	ApplicationCount int
	InterviewCount   int
	StatusCount      map[string]int
	EducationCount   map[string]int
	Candidates       []candidateFact
}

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

// buildRecruitFacts 汇总当前 HR 的岗位、投递、面试和候选人资料，作为 AI 回答依据。
func (s *AIChatService) buildRecruitFacts(ctx context.Context, hrID int64) (recruitFacts, error) {
	var jobs []model.Job
	if err := s.db.WithContext(ctx).Where(&model.Job{HRID: hrID}).Order("id DESC").Find(&jobs).Error; err != nil {
		return recruitFacts{}, err
	}
	jobIDs := make([]int64, 0, len(jobs))
	jobTitle := map[int64]string{}
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
		jobTitle[job.ID] = job.Title
	}

	facts := recruitFacts{
		JobCount:       len(jobs),
		StatusCount:    map[string]int{},
		EducationCount: map[string]int{},
	}
	if len(jobIDs) == 0 {
		facts.Text = "该 HR 暂时没有发布岗位，也没有候选人投递数据。"
		return facts, nil
	}

	var applications []model.Application
	if err := s.db.WithContext(ctx).Where("job_id IN ?", jobIDs).Find(&applications).Error; err != nil {
		return recruitFacts{}, err
	}
	facts.ApplicationCount = len(applications)

	candidateIDs := make([]int64, 0, len(applications))
	seen := map[int64]bool{}
	for _, app := range applications {
		facts.StatusCount[app.Status]++
		if !seen[app.CandidateID] {
			candidateIDs = append(candidateIDs, app.CandidateID)
			seen[app.CandidateID] = true
		}
	}

	profiles := map[int64]model.CandidateProfile{}
	if len(candidateIDs) > 0 {
		var rows []model.CandidateProfile
		if err := s.db.WithContext(ctx).Where("user_id IN ?", candidateIDs).Find(&rows).Error; err != nil {
			return recruitFacts{}, err
		}
		for _, profile := range rows {
			profiles[profile.UserID] = profile
		}
	}

	for _, app := range applications {
		profile := profiles[app.CandidateID]
		name := profile.RealName
		if name == "" {
			name = fmt.Sprintf("候选人%d", app.CandidateID)
		}
		if profile.Education != "" {
			facts.EducationCount[profile.Education]++
		}
		facts.Candidates = append(facts.Candidates, candidateFact{
			Name:      name,
			JobTitle:  jobTitle[app.JobID],
			Status:    app.Status,
			School:    profile.School,
			Education: profile.Education,
			Skills:    profile.Skills,
			Phone:     profile.Phone,
			Email:     profile.Email,
		})
	}

	var interviewCount int64
	if err := s.db.WithContext(ctx).Model(&model.Interview{}).Where(&model.Interview{HRID: hrID}).Count(&interviewCount).Error; err != nil {
		return recruitFacts{}, err
	}
	facts.InterviewCount = int(interviewCount)
	facts.Text = facts.String()
	return facts, nil
}

// String 把招聘统计数据整理成适合塞进大模型上下文的纯文本。
func (f recruitFacts) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "岗位数量：%d\n", f.JobCount)
	fmt.Fprintf(&b, "投递数量：%d\n", f.ApplicationCount)
	fmt.Fprintf(&b, "面试数量：%d\n", f.InterviewCount)
	fmt.Fprintf(&b, "投递状态统计：%s\n", formatCountMap(f.StatusCount))
	fmt.Fprintf(&b, "学历统计：%s\n", formatCountMap(f.EducationCount))
	b.WriteString("候选人列表：\n")
	for _, c := range f.Candidates {
		fmt.Fprintf(&b, "- %s，岗位：%s，状态：%s，学校：%s，学历：%s，技能：%s，电话：%s，邮箱：%s\n",
			c.Name, c.JobTitle, c.Status, c.School, c.Education, c.Skills, c.Phone, c.Email)
	}
	return b.String()
}

// fallbackAnswer 在大模型不可用时，用关键词匹配给出一个基础但可靠的回答。
func (s *AIChatService) fallbackAnswer(question string, facts recruitFacts) string {
	q := strings.ToLower(question)
	if strings.Contains(q, "多少") || strings.Contains(q, "几个") || strings.Contains(q, "统计") {
		return fmt.Sprintf("当前共有 %d 个岗位、%d 条投递、%d 个面试安排。投递状态统计：%s。学历统计：%s。",
			facts.JobCount, facts.ApplicationCount, facts.InterviewCount, formatCountMap(facts.StatusCount), formatCountMap(facts.EducationCount))
	}

	matched := make([]candidateFact, 0)
	for _, c := range facts.Candidates {
		haystack := strings.ToLower(strings.Join([]string{c.Name, c.JobTitle, c.Status, c.School, c.Education, c.Skills}, " "))
		if containsAnyKeyword(q, haystack) {
			matched = append(matched, c)
		}
	}
	if len(matched) == 0 {
		return "我已经查询了当前 HR 名下的真实数据，但没有找到特别匹配这个问题的候选人。你可以换成更明确的问法，比如“会 Go 的候选人有哪些”或“硕士候选人有几个”。"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "找到 %d 位相关候选人：\n", len(matched))
	for _, c := range matched {
		fmt.Fprintf(&b, "- %s：投递“%s”，状态 %s，学历 %s，技能 %s。\n", c.Name, c.JobTitle, c.Status, c.Education, c.Skills)
	}
	return b.String()
}

// containsAnyKeyword 判断问题中的关键词是否命中候选人资料文本。
func containsAnyKeyword(question, haystack string) bool {
	words := strings.FieldsFunc(question, func(r rune) bool {
		return r == ' ' || r == '，' || r == ',' || r == '？' || r == '?' || r == '的' || r == '有'
	})
	for _, word := range words {
		word = strings.TrimSpace(strings.ToLower(word))
		if len([]rune(word)) >= 2 && strings.Contains(haystack, word) {
			return true
		}
	}
	return false
}

// formatCountMap 把统计 map 转成中文可读文本。
func formatCountMap(values map[string]int) string {
	if len(values) == 0 {
		return "暂无"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if strings.TrimSpace(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", key, values[key]))
	}
	if len(parts) == 0 {
		return "暂无"
	}
	return strings.Join(parts, "，")
}
