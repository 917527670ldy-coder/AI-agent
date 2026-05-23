package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"logic-grpc-service/internal/model"

	"gorm.io/gorm"
)

type ragDoc struct {
	ApplicationID int64
	CandidateID   int64
	JobID         int64
	ResumeID      int64
	Text          string
	Vector        []float64
}

type ragHit struct {
	Score float64
	Text  string
}

// maybeBuildRAGContext 仅对“匹配、筛选、推荐”类问题走向量检索，并拼装 TopK 证据。
func (s *AIChatService) maybeBuildRAGContext(ctx context.Context, hrID int64, question string) (string, error) {
	if !isRAGIntent(question) {
		return "", nil
	}

	sourceVersion, err := s.computeRAGSourceVersion(ctx, hrID)
	if err != nil {
		return "", err
	}

	// 调试期策略：每次 RAG 提问都重建索引，确保新数据立刻可见。
	if err := s.rebuildRAGIndex(ctx, hrID, sourceVersion); err != nil {
		return "", err
	}
	log.Printf("rag index rebuilt: hr_id=%d version=%s", hrID, sourceVersion)

	docs, err := s.loadIndexedRAGDocs(ctx, hrID, sourceVersion)
	if err != nil {
		return "", err
	}
	if len(docs) == 0 {
		return "", nil
	}

	qVec, err := s.embedText(ctx, question)
	if err != nil {
		return "", err
	}

	hits := make([]ragHit, 0, len(docs))
	for _, d := range docs {
		hits = append(hits, ragHit{
			Score: cosine(qVec, d.Vector),
			Text:  d.Text,
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })

	limit := 5
	if len(hits) < limit {
		limit = len(hits)
	}
	var b strings.Builder
	b.WriteString("RAG检索候选证据(TopK):\n")
	for i := 0; i < limit; i++ {
		b.WriteString(fmt.Sprintf("%d) score=%.4f %s\n", i+1, hits[i].Score, hits[i].Text))
	}
	return b.String(), nil
}

// rebuildRAGIndex 重建某个 HR 的 RAG 索引。
func (s *AIChatService) rebuildRAGIndex(ctx context.Context, hrID int64, sourceVersion string) error {
	rawDocs, err := s.loadRAGDocs(ctx, hrID)
	if err != nil {
		return err
	}
	if len(rawDocs) == 0 {
		return nil
	}

	records := make([]model.RAGIndex, 0, len(rawDocs))
	for _, d := range rawDocs {
		vec, embErr := s.embedText(ctx, d.Text)
		if embErr != nil || len(vec) == 0 {
			continue
		}
		vecBytes, _ := json.Marshal(vec)
		records = append(records, model.RAGIndex{
			HRID:          hrID,
			SourceVersion: sourceVersion,
			ApplicationID: d.ApplicationID,
			JobID:         d.JobID,
			CandidateID:   d.CandidateID,
			ResumeID:      d.ResumeID,
			DocText:       d.Text,
			EmbeddingJSON: string(vecBytes),
		})
	}
	if len(records) == 0 {
		return nil
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("hr_id = ?", hrID).Delete(&model.RAGIndex{}).Error; err != nil {
			return err
		}
		return tx.Create(&records).Error
	})
}

// loadIndexedRAGDocs 从持久化索引读取向量和文本，避免每次都重新 embedding。
func (s *AIChatService) loadIndexedRAGDocs(ctx context.Context, hrID int64, sourceVersion string) ([]ragDoc, error) {
	var rows []model.RAGIndex
	if err := s.db.WithContext(ctx).
		Where("hr_id = ? AND source_version = ?", hrID, sourceVersion).
		Order("id DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	docs := make([]ragDoc, 0, len(rows))
	for _, r := range rows {
		var vec []float64
		if err := json.Unmarshal([]byte(r.EmbeddingJSON), &vec); err != nil || len(vec) == 0 {
			continue
		}
		docs = append(docs, ragDoc{
			ApplicationID: r.ApplicationID,
			CandidateID:   r.CandidateID,
			JobID:         r.JobID,
			ResumeID:      r.ResumeID,
			Text:          r.DocText,
			Vector:        vec,
		})
	}
	return docs, nil
}

// computeRAGSourceVersion 计算 HR 语料版本，业务数据变化后触发重建。
func (s *AIChatService) computeRAGSourceVersion(ctx context.Context, hrID int64) (string, error) {
	jobIDs, err := s.findHRJobIDsForRAG(ctx, hrID)
	if err != nil {
		return "", err
	}
	if len(jobIDs) == 0 {
		return "empty", nil
	}

	var jobs []model.Job
	if err := s.db.WithContext(ctx).Select("id,updated_at").Where("id IN ?", jobIDs).Find(&jobs).Error; err != nil {
		return "", err
	}

	var applications []model.Application
	if err := s.db.WithContext(ctx).Select("id,candidate_id,resume_id,updated_at").Where("job_id IN ?", jobIDs).Find(&applications).Error; err != nil {
		return "", err
	}

	candidateIDs := make([]int64, 0, len(applications))
	seenCandidates := map[int64]bool{}
	for _, app := range applications {
		if !seenCandidates[app.CandidateID] {
			seenCandidates[app.CandidateID] = true
			candidateIDs = append(candidateIDs, app.CandidateID)
		}
	}

	var profiles []model.CandidateProfile
	if len(candidateIDs) > 0 {
		if err := s.db.WithContext(ctx).Select("user_id,updated_at").Where("user_id IN ?", candidateIDs).Find(&profiles).Error; err != nil {
			return "", err
		}
	}

	// 版本计算看候选人名下“全部简历”，而不是只看 application.resume_id。
	var resumes []model.Resume
	if len(candidateIDs) > 0 {
		if err := s.db.WithContext(ctx).Select("id,user_id,created_at").Where("user_id IN ?", candidateIDs).Find(&resumes).Error; err != nil {
			return "", err
		}
	}

	maxUnix := int64(0)
	updateMax := func(t time.Time) {
		ts := t.Unix()
		if ts > maxUnix {
			maxUnix = ts
		}
	}
	for _, row := range jobs {
		updateMax(row.UpdatedAt)
	}
	for _, row := range applications {
		updateMax(row.UpdatedAt)
	}
	for _, row := range profiles {
		updateMax(row.UpdatedAt)
	}
	for _, row := range resumes {
		updateMax(row.CreatedAt)
	}

	version := strings.Join([]string{
		"v8",
		"hr:" + strconv.FormatInt(hrID, 10),
		"jobs:" + strconv.Itoa(len(jobs)),
		"apps:" + strconv.Itoa(len(applications)),
		"profiles:" + strconv.Itoa(len(profiles)),
		"resumes:" + strconv.Itoa(len(resumes)),
		"max:" + strconv.FormatInt(maxUnix, 10),
	}, "|")
	return version, nil
}

// loadRAGDocs 构造 RAG 语料：结构化资料 + OSS 简历文本。
func (s *AIChatService) loadRAGDocs(ctx context.Context, hrID int64) ([]ragDoc, error) {
	jobIDs, err := s.findHRJobIDsForRAG(ctx, hrID)
	if err != nil || len(jobIDs) == 0 {
		return nil, err
	}

	var applications []model.Application
	if err := s.db.WithContext(ctx).Preload("Job").Where("job_id IN ?", jobIDs).Find(&applications).Error; err != nil {
		return nil, err
	}
	if len(applications) == 0 {
		return nil, nil
	}

	profiles, err := s.findProfilesByApplicationsForRAG(ctx, applications)
	if err != nil {
		return nil, err
	}
	resumes, err := s.findResumesByApplicationsForRAG(ctx, applications)
	if err != nil {
		return nil, err
	}
	latestResumes, err := s.findLatestResumesByCandidatesForRAG(ctx, applications)
	if err != nil {
		return nil, err
	}

	docs := make([]ragDoc, 0, len(applications))
	for _, app := range applications {
		p := profiles[app.CandidateID]
		if p == nil {
			continue
		}

		name := strings.TrimSpace(p.RealName)
		if name == "" {
			name = fmt.Sprintf("候选人%d", app.CandidateID)
		}

		var resumeForRAG *model.Resume
		if latest := latestResumes[app.CandidateID]; latest != nil {
			resumeForRAG = latest
		} else if res := resumes[app.ResumeID]; res != nil {
			resumeForRAG = res
		}

		resumeText := ""
		resumeMeta := "无简历记录"
		if resumeForRAG != nil {
			resumeMeta = fmt.Sprintf("简历ID:%d 文件:%s", resumeForRAG.ID, resumeForRAG.FileName)
			resumeText = s.extractResumeTextForRAG(ctx, *resumeForRAG)
		}
		if strings.TrimSpace(resumeText) == "" {
			resumeText = "无可用简历正文"
		}

		text := fmt.Sprintf(
			"候选人:%s; 学校:%s; 学历:%s; 技能:%s; 项目:%s; 投递岗位:%s; 岗位要求:%s; 当前状态:%s; 简历元数据:%s; 简历文本:%s",
			name, p.School, p.Education, p.Skills, p.ProjectExperience, app.Job.Title, app.Job.Requirements, app.Status, resumeMeta, trimForRAG(resumeText, 4000),
		)
		docs = append(docs, ragDoc{
			ApplicationID: app.ID,
			CandidateID:   app.CandidateID,
			JobID:         app.JobID,
			ResumeID:      app.ResumeID,
			Text:          text,
		})
	}
	return docs, nil
}

func (s *AIChatService) findLatestResumesByCandidatesForRAG(ctx context.Context, applications []model.Application) (map[int64]*model.Resume, error) {
	candidateIDs := make([]int64, 0, len(applications))
	seen := map[int64]bool{}
	for _, app := range applications {
		if app.CandidateID <= 0 || seen[app.CandidateID] {
			continue
		}
		seen[app.CandidateID] = true
		candidateIDs = append(candidateIDs, app.CandidateID)
	}
	result := map[int64]*model.Resume{}
	if len(candidateIDs) == 0 {
		return result, nil
	}

	var rows []model.Resume
	if err := s.db.WithContext(ctx).Where("user_id IN ?", candidateIDs).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		row := rows[i]
		if _, ok := result[row.UserID]; !ok {
			result[row.UserID] = &row
		}
	}
	return result, nil
}

func (s *AIChatService) findHRJobIDsForRAG(ctx context.Context, hrID int64) ([]int64, error) {
	var jobs []model.Job
	if err := s.db.WithContext(ctx).Select("id").Where(&model.Job{HRID: hrID}).Find(&jobs).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids, nil
}

func (s *AIChatService) findProfilesByApplicationsForRAG(ctx context.Context, applications []model.Application) (map[int64]*model.CandidateProfile, error) {
	ids := make([]int64, 0, len(applications))
	seen := map[int64]bool{}
	for _, app := range applications {
		if !seen[app.CandidateID] {
			ids = append(ids, app.CandidateID)
			seen[app.CandidateID] = true
		}
	}

	profiles := map[int64]*model.CandidateProfile{}
	if len(ids) == 0 {
		return profiles, nil
	}

	var rows []model.CandidateProfile
	if err := s.db.WithContext(ctx).Where("user_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		p := rows[i]
		profiles[p.UserID] = &p
	}
	return profiles, nil
}

func (s *AIChatService) findResumesByApplicationsForRAG(ctx context.Context, applications []model.Application) (map[int64]*model.Resume, error) {
	ids := make([]int64, 0, len(applications))
	seen := map[int64]bool{}
	for _, app := range applications {
		if app.ResumeID <= 0 || seen[app.ResumeID] {
			continue
		}
		ids = append(ids, app.ResumeID)
		seen[app.ResumeID] = true
	}

	result := map[int64]*model.Resume{}
	if len(ids) == 0 {
		return result, nil
	}

	var rows []model.Resume
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		row := rows[i]
		result[row.ID] = &row
	}
	return result, nil
}

func isRAGIntent(question string) bool {
	q := strings.ToLower(strings.TrimSpace(question))
	keywords := []string{
		"匹配", "推荐", "筛选", "适合", "简历", "技能", "经验", "几年",
		"top", "排序", "对比", "最合适", "候选人",
	}
	for _, kw := range keywords {
		if strings.Contains(q, kw) {
			return true
		}
	}
	return false
}

// embedText 优先走模型 embedding，失败时回退本地哈希向量。
func (s *AIChatService) embedText(ctx context.Context, text string) ([]float64, error) {
	if (s.aiConf.Provider == "bailian" || s.aiConf.Provider == "openai") && s.aiConf.APIKey != "" {
		vec, err := s.remoteEmbedding(ctx, text)
		if err == nil && len(vec) > 0 {
			return vec, nil
		}
	}
	return localHashEmbedding(text, 256), nil
}

type embeddingRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type embeddingResponse struct {
	Data []struct {
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

func (s *AIChatService) remoteEmbedding(ctx context.Context, text string) ([]float64, error) {
	baseURL := strings.TrimRight(s.aiConf.BaseURL, "/")
	if baseURL == "" && s.aiConf.Provider == "bailian" {
		baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}
	if baseURL == "" {
		return nil, fmt.Errorf("embedding base url is empty")
	}

	model := strings.TrimSpace(s.aiConf.EmbeddingModel)
	if model == "" {
		model = "text-embedding-v4"
	}

	body, _ := json.Marshal(embeddingRequest{Model: model, Input: text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.aiConf.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding http status: %d", resp.StatusCode)
	}

	var out embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("empty embedding result")
	}
	return out.Data[0].Embedding, nil
}

func localHashEmbedding(text string, dim int) []float64 {
	vec := make([]float64, dim)
	terms := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r == ' ' || r == ',' || r == '，' || r == ';' || r == '；' || r == ':' || r == '：'
	})
	if len(terms) == 0 {
		return vec
	}
	for _, t := range terms {
		h := fnv.New32a()
		_, _ = h.Write([]byte(t))
		idx := int(h.Sum32()) % dim
		vec[idx] += 1
	}
	return normalize(vec)
}

func cosine(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func normalize(v []float64) []float64 {
	var n float64
	for _, x := range v {
		n += x * x
	}
	if n == 0 {
		return v
	}
	n = math.Sqrt(n)
	for i := range v {
		v[i] /= n
	}
	return v
}

func trimForRAG(text string, max int) string {
	text = strings.TrimSpace(text)
	if len(text) <= max {
		return text
	}
	return text[:max]
}

