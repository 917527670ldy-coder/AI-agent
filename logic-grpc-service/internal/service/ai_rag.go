package service

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"logic-grpc-service/internal/model"

	aclopenai "github.com/cloudwego/eino-ext/libs/acl/openai"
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

const ragIndexSchemaVersion = "v9_docx_parser"

// maybeBuildRAGContext 仅对“匹配、筛选、推荐”类问题走向量检索，并拼装 TopK 证据。
func (s *AIChatService) maybeBuildRAGContext(ctx context.Context, hrID int64, question string) (string, error) {
	return s.maybeBuildRAGContextWithCandidate(ctx, hrID, question, "")
}

func (s *AIChatService) maybeBuildRAGContextWithCandidate(ctx context.Context, hrID int64, question, candidateName string) (string, error) {
	sourceVersion, err := s.computeRAGSourceVersion(ctx, hrID)
	if err != nil {
		return "", err
	}

	var existing int64
	if err := s.db.WithContext(ctx).
		Model(&model.RAGIndex{}).
		Where("hr_id = ? AND source_version = ?", hrID, sourceVersion).
		Count(&existing).Error; err != nil {
		return "", err
	}
	if existing == 0 {
		if err := s.rebuildRAGIndex(ctx, hrID, sourceVersion); err != nil {
			return "", err
		}
		log.Printf("rag index rebuilt: hr_id=%d version=%s", hrID, sourceVersion)
	}

	docs, err := s.loadIndexedRAGDocs(ctx, hrID, sourceVersion)
	if err != nil {
		return "", err
	}
	if len(docs) == 0 {
		return "", nil
	}
	if hasSuspiciousRAGIndexContent(docs) {
		log.Printf("rag index suspicious content detected, rebuilding: hr_id=%d version=%s", hrID, sourceVersion)
		if rebuildErr := s.rebuildRAGIndex(ctx, hrID, sourceVersion); rebuildErr == nil {
			if refreshed, loadErr := s.loadIndexedRAGDocs(ctx, hrID, sourceVersion); loadErr == nil && len(refreshed) > 0 {
				docs = refreshed
				log.Printf("rag index rebuilt after suspicious content: hr_id=%d version=%s", hrID, sourceVersion)
			}
		}
	}
	if strings.TrimSpace(candidateName) != "" {
		filtered := make([]ragDoc, 0, len(docs))
		name := strings.TrimSpace(candidateName)
		for _, d := range docs {
			if strings.Contains(d.Text, "候选人:"+name) {
				filtered = append(filtered, d)
			}
		}
		if len(filtered) > 0 {
			docs = filtered
		}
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

func hasSuspiciousRAGIndexContent(docs []ragDoc) bool {
	for _, d := range docs {
		t := d.Text
		if strings.Contains(t, "[Content_Types].xml") ||
			strings.Contains(t, "_rels/.rels") ||
			strings.Contains(t, "word/_rels/document.xml.rels") {
			return true
		}
	}
	return false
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
		chunks := splitRAGText(d.Text, 900, 120)
		for _, chunk := range chunks {
			vec, embErr := s.embedText(ctx, chunk)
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
				DocText:       chunk,
				EmbeddingJSON: string(vecBytes),
			})
		}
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
		ragIndexSchemaVersion,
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

// embedText 优先走模型 embedding，失败时回退本地哈希向量。
func (s *AIChatService) embedText(ctx context.Context, text string) ([]float64, error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("embedText panic recovered: %v", r)
		}
	}()

	if (s.aiConf.Provider == "bailian" || s.aiConf.Provider == "openai") && s.aiConf.APIKey != "" {
		var remoteVec []float64
		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("remote embedding panic recovered: %v", r)
				}
			}()

			baseURL := strings.TrimRight(s.aiConf.BaseURL, "/")
			if baseURL == "" && s.aiConf.Provider == "bailian" {
				baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
			}
			model := strings.TrimSpace(s.aiConf.EmbeddingModel)
			if model == "" {
				model = "text-embedding-v4"
			}
			embedder, err := aclopenai.NewEmbeddingClient(ctx, &aclopenai.EmbeddingConfig{
				APIKey:  s.aiConf.APIKey,
				BaseURL: baseURL,
				Model:   model,
			})
			if err != nil {
				return
			}
			vectors, embErr := embedder.EmbedStrings(ctx, []string{text})
			if embErr == nil && len(vectors) > 0 && len(vectors[0]) > 0 {
				remoteVec = vectors[0]
			}
		}()
		if len(remoteVec) > 0 {
			return remoteVec, nil
		}
	}
	return localHashEmbedding(text, 256), nil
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

func splitRAGText(text string, chunkSize, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if chunkSize <= 0 {
		return []string{text}
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= chunkSize {
		overlap = chunkSize / 4
	}

	runes := []rune(text)
	if len(runes) <= chunkSize {
		return []string{text}
	}

	step := chunkSize - overlap
	if step <= 0 {
		step = chunkSize
	}

	chunks := make([]string, 0, (len(runes)/step)+1)
	for start := 0; start < len(runes); start += step {
		end := start + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		part := strings.TrimSpace(string(runes[start:end]))
		if part != "" {
			chunks = append(chunks, part)
		}
		if end == len(runes) {
			break
		}
	}
	return chunks
}

