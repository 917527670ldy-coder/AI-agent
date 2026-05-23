package model

import "time"

type CandidateProfile struct {
	ID                int64     `json:"id" gorm:"primaryKey"`
	UserID            int64     `json:"user_id" gorm:"uniqueIndex:user_id;not null"`
	Username          string    `json:"username,omitempty" gorm:"-"`
	RealName          string    `json:"real_name" gorm:"size:64;not null;default:''"`
	Phone             string    `json:"phone" gorm:"size:32;not null;default:''"`
	Email             string    `json:"email" gorm:"size:128;not null;default:''"`
	School            string    `json:"school" gorm:"size:128;not null;default:''"`
	Education         string    `json:"education" gorm:"size:64;not null;default:''"`
	Skills            string    `json:"skills" gorm:"type:text;not null"`
	ProjectExperience string    `json:"project_experience" gorm:"type:text;not null"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Application struct {
	ID                int64     `json:"id" gorm:"primaryKey"`
	JobID             int64     `json:"job_id" gorm:"uniqueIndex:uk_applications_job_candidate;index;not null"`
	CandidateID       int64     `json:"candidate_id" gorm:"uniqueIndex:uk_applications_job_candidate;index;not null"`
	ResumeID          int64     `json:"resume_id,omitempty"`
	Status            string    `json:"status" gorm:"size:32;not null;default:submitted"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	Job               Job       `json:"-" gorm:"foreignKey:JobID"`
	Candidate         User      `json:"-" gorm:"foreignKey:CandidateID"`
	Resume            Resume    `json:"-" gorm:"foreignKey:ResumeID"`
	JobTitle          string    `json:"job_title,omitempty" gorm:"-"`
	JobLocation       string    `json:"job_location,omitempty" gorm:"-"`
	JobSalary         string    `json:"job_salary,omitempty" gorm:"-"`
	CandidateUsername string    `json:"candidate_username,omitempty" gorm:"-"`
	RealName          string    `json:"real_name,omitempty" gorm:"-"`
	Phone             string    `json:"phone,omitempty" gorm:"-"`
	Email             string    `json:"email,omitempty" gorm:"-"`
	School            string    `json:"school,omitempty" gorm:"-"`
	Education         string    `json:"education,omitempty" gorm:"-"`
	Skills            string    `json:"skills,omitempty" gorm:"-"`
	ProjectExperience string    `json:"project_experience,omitempty" gorm:"-"`
	ResumeFileName    string    `json:"resume_file_name,omitempty" gorm:"-"`
}

type Resume struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	UserID    int64     `json:"user_id" gorm:"index;not null"`
	ObjectKey string    `json:"object_key" gorm:"size:255;not null"`
	FileName  string    `json:"file_name" gorm:"size:255;not null"`
	FileType  string    `json:"file_type" gorm:"size:32;not null"`
	FileSize  int64     `json:"file_size" gorm:"not null;default:0"`
	CreatedAt time.Time `json:"created_at"`
}
