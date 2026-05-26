package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
)

// buildRecruitTools 构建给 Agent 使用的工具列表。
func (s *AIChatService) buildRecruitTools(_ context.Context, hrID int64) ([]tool.BaseTool, error) {
	overviewTool, err := toolutils.InferTool("get_recruit_overview", "获取当前HR招聘全局统计（岗位数、投递数、面试数、状态分布、学历分布）。仅用于统计类问题。", func(ctx context.Context, _ struct{}) (string, error) {
		log.Printf("tool called: get_recruit_overview hr_id=%d", hrID)
		facts, err := s.buildRecruitFacts(ctx, hrID)
		if err != nil {
			return "", err
		}
		return facts.String(), nil
	})
	if err != nil {
		return nil, err
	}

	type searchCandidatesInput struct {
		Keyword string `json:"keyword" jsonschema:"required" jsonschema_description:"候选人检索关键词，如技能、学历、学校、姓名"`
	}
	searchTool, err := toolutils.InferTool("search_candidates", "按关键词检索候选人并返回匹配结果。适用于“找人/筛选/哪些候选人”问题。", func(ctx context.Context, input searchCandidatesInput) (string, error) {
		log.Printf("tool called: search_candidates hr_id=%d keyword=%q", hrID, input.Keyword)
		facts, err := s.buildRecruitFacts(ctx, hrID)
		if err != nil {
			return "", err
		}
		q := strings.ToLower(strings.TrimSpace(input.Keyword))
		if q == "" {
			return "关键词不能为空", nil
		}

		matched := make([]candidateFact, 0)
		for _, c := range facts.Candidates {
			haystack := strings.ToLower(strings.Join([]string{c.Name, c.JobTitle, c.Status, c.School, c.Education, c.Skills}, " "))
			if containsAnyKeyword(q, haystack) {
				matched = append(matched, c)
			}
		}
		if len(matched) == 0 {
			return "未找到匹配候选人", nil
		}

		var b strings.Builder
		fmt.Fprintf(&b, "匹配到 %d 位候选人:\n", len(matched))
		for _, c := range matched {
			fmt.Fprintf(&b, "- %s | 岗位:%s | 状态:%s | 学历:%s | 技能:%s\n", c.Name, c.JobTitle, c.Status, c.Education, c.Skills)
		}
		return b.String(), nil
	})
	if err != nil {
		return nil, err
	}

	type ragInput struct {
		Query string `json:"query" jsonschema:"required" jsonschema_description:"需要做RAG检索的问题"`
	}
	ragTool, err := toolutils.InferTool("retrieve_rag_evidence", "执行候选人简历语义检索并返回TopK证据。凡是问题涉及“简历内容/项目经历/技能细节/亮点分析/匹配理由”，必须调用本工具。参数query应直接包含用户原问题（可带候选人姓名）。", func(ctx context.Context, input ragInput) (string, error) {
		q := strings.TrimSpace(input.Query)
		log.Printf("tool called: retrieve_rag_evidence hr_id=%d query=%q", hrID, q)
		if q == "" {
			return "query不能为空", nil
		}
		facts, err := s.buildRecruitFacts(ctx, hrID)
		if err != nil {
			return "", err
		}
		candidateName := detectCandidateNameFromQuery(q, facts.Candidates)
		if candidateName != "" {
			log.Printf("rag candidate constraint: hr_id=%d candidate=%q", hrID, candidateName)
		}
		return s.maybeBuildRAGContextWithCandidate(ctx, hrID, q, candidateName)
	})
	if err != nil {
		return nil, err
	}

	return []tool.BaseTool{overviewTool, searchTool, ragTool}, nil
}

// containsAnyKeyword 判断用户关键词是否命中候选人文本索引。
func containsAnyKeyword(question, haystack string) bool {
	words := strings.FieldsFunc(question, func(r rune) bool {
		return r == ' ' || r == '，' || r == ',' || r == '。' || r == '?' || r == '的' || r == '有'
	})
	for _, word := range words {
		word = strings.TrimSpace(strings.ToLower(word))
		if len([]rune(word)) >= 2 && strings.Contains(haystack, word) {
			return true
		}
	}
	return false
}

// detectCandidateNameFromQuery 从用户问题中抽取候选人姓名（用于 RAG 结果过滤）。
func detectCandidateNameFromQuery(query string, candidates []candidateFact) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	for _, c := range candidates {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if strings.Contains(q, name) {
			return name
		}
	}
	return ""
}
