package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"logic-grpc-service/internal/model"
)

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

	facts := recruitFacts{JobCount: len(jobs), StatusCount: map[string]int{}, EducationCount: map[string]int{}}
	if len(jobIDs) == 0 {
		facts.Text = "该HR暂无岗位与投递数据"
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

func (f recruitFacts) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "岗位数量: %d\n", f.JobCount)
	fmt.Fprintf(&b, "投递数量: %d\n", f.ApplicationCount)
	fmt.Fprintf(&b, "面试数量: %d\n", f.InterviewCount)
	fmt.Fprintf(&b, "投递状态统计: %s\n", formatCountMap(f.StatusCount))
	fmt.Fprintf(&b, "学历统计: %s\n", formatCountMap(f.EducationCount))
	b.WriteString("候选人列表:\n")
	for _, c := range f.Candidates {
		fmt.Fprintf(&b, "- %s, 岗位:%s, 状态:%s, 学校:%s, 学历:%s, 技能:%s, 电话:%s, 邮箱:%s\n",
			c.Name, c.JobTitle, c.Status, c.School, c.Education, c.Skills, c.Phone, c.Email)
	}
	return b.String()
}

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
