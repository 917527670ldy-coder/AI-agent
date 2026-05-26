package service

import (
	"context"

	"logic-grpc-service/internal/model"

	"gorm.io/gorm"
)

func (s *InterviewService) findHRApplicationWithJob(ctx context.Context, hrID, applicationID int64) (model.Application, error) {
	var app model.Application
	err := s.db.WithContext(ctx).
		Joins("JOIN jobs ON jobs.id = applications.job_id").
		Where("applications.id = ? AND jobs.hr_id = ?", applicationID, hrID).
		Preload("Job").
		Preload("Candidate").
		First(&app).Error
	return app, err
}

func (s *InterviewService) fillInterviewViews(ctx context.Context, interviews []model.Interview) {
	for i := range interviews {
		it := &interviews[i]
		if it.JobTitle == "" {
			it.JobTitle = it.Job.Title
		}
		if it.CandidateName == "" {
			it.CandidateName = it.Candidate.Username
		}

		var profile model.CandidateProfile
		err := s.db.WithContext(ctx).
			Where(&model.CandidateProfile{UserID: it.CandidateID}).
			First(&profile).Error
		if err == nil {
			it.CandidateName = profile.RealName
			it.CandidatePhone = profile.Phone
			it.CandidateEmail = profile.Email
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			continue
		}
	}
}
