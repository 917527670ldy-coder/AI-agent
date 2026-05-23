package model

import "time"

type Job struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	HRID         int64     `json:"hr_id" gorm:"index;not null"`
	Title        string    `json:"title" gorm:"size:100;not null"`
	Description  string    `json:"description" gorm:"type:text;not null"`
	Requirements string    `json:"requirements" gorm:"type:text;not null"`
	Location     string    `json:"location" gorm:"size:100;not null;default:''"`
	Salary       string    `json:"salary" gorm:"size:100;not null;default:''"`
	Status       string    `json:"status" gorm:"size:32;index;not null;default:open"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
