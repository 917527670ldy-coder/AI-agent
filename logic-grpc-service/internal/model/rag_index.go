package model

import "time"

// RAGIndex 保存 HR 维度的简历检索索引（文本+向量）。
// 这里先用 JSON 存储向量，方便在现有 MySQL 上快速落地。
type RAGIndex struct {
	ID            int64     `json:"id" gorm:"primaryKey"`
	HRID          int64     `json:"hr_id" gorm:"index;not null"`
	SourceVersion string    `json:"source_version" gorm:"size:128;index;not null"`
	ApplicationID int64     `json:"application_id" gorm:"index;not null"`
	JobID         int64     `json:"job_id" gorm:"index;not null"`
	CandidateID   int64     `json:"candidate_id" gorm:"index;not null"`
	ResumeID      int64     `json:"resume_id" gorm:"index;not null"`
	DocText       string    `json:"doc_text" gorm:"type:longtext;not null"`
	EmbeddingJSON string    `json:"embedding_json" gorm:"type:longtext;not null"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
