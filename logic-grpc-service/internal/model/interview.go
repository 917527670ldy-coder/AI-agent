package model

import "time"

type Interview struct {
	ID             int64       `json:"id" gorm:"primaryKey"`
	ApplicationID  int64       `json:"application_id" gorm:"index;not null"`
	JobID          int64       `json:"job_id" gorm:"index;not null"`
	HRID           int64       `json:"hr_id" gorm:"index;not null"`
	CandidateID    int64       `json:"candidate_id" gorm:"index;not null"`
	InterviewTime  time.Time   `json:"interview_time" gorm:"not null"`
	Mode           string      `json:"mode" gorm:"size:32;not null;default:online"`
	Location       string      `json:"location" gorm:"size:255;not null;default:''"`
	Note           string      `json:"note" gorm:"type:text;not null"`
	Status         string      `json:"status" gorm:"size:32;not null;default:scheduled"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
	Job            Job         `json:"-" gorm:"foreignKey:JobID"`
	Candidate      User        `json:"-" gorm:"foreignKey:CandidateID"`
	Application    Application `json:"-" gorm:"foreignKey:ApplicationID"`
	JobTitle       string      `json:"job_title,omitempty" gorm:"-"`
	CandidateName  string      `json:"candidate_name,omitempty" gorm:"-"`
	CandidatePhone string      `json:"candidate_phone,omitempty" gorm:"-"`
	CandidateEmail string      `json:"candidate_email,omitempty" gorm:"-"`
}
