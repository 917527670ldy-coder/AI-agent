package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"logic-grpc-service/internal/model"
)

func (s *CandidateService) findLatestResume(ctx context.Context, userID int64) (*model.Resume, error) {
	var resume model.Resume
	if err := s.db.WithContext(ctx).Where(&model.Resume{UserID: userID}).Order("id DESC").First(&resume).Error; err != nil {
		return nil, err
	}
	return &resume, nil
}

func (s *CandidateService) hasInterviewForApplication(ctx context.Context, applicationID int64) bool {
	var count int64
	s.db.WithContext(ctx).Model(&model.Interview{}).
		Where(&model.Interview{ApplicationID: applicationID}).
		Count(&count)
	return count > 0
}

func canUpdateApplicationStatus(current, next string) bool {
	if current == next {
		return true
	}
	switch current {
	case "submitted":
		return next == "viewed" || next == "interview" || next == "rejected"
	case "viewed":
		return next == "interview" || next == "rejected"
	case "interview":
		return next == "rejected"
	case "rejected":
		return false
	default:
		return false
	}
}

func (s *CandidateService) missingApplicationProfileFields(ctx context.Context, userID int64) ([]string, error) {
	var profile model.CandidateProfile
	err := s.db.WithContext(ctx).Where(&model.CandidateProfile{UserID: userID}).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return []string{"real name", "phone", "school", "education", "skills", "project experience"}, nil
	}
	if err != nil {
		return nil, err
	}

	missing := make([]string, 0)
	required := []struct {
		name  string
		value string
	}{
		{name: "real name", value: profile.RealName},
		{name: "phone", value: profile.Phone},
		{name: "school", value: profile.School},
		{name: "education", value: profile.Education},
		{name: "skills", value: profile.Skills},
		{name: "project experience", value: profile.ProjectExperience},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, field.name)
		}
	}
	return missing, nil
}

func (s *CandidateService) isJobOpen(ctx context.Context, jobID int64) bool {
	var count int64
	s.db.WithContext(ctx).Model(&model.Job{}).
		Where(&model.Job{ID: jobID, Status: "open"}).
		Count(&count)
	return count > 0
}

func (s *CandidateService) findHRJobIDs(ctx context.Context, hrID int64) ([]int64, error) {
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

func (s *CandidateService) findHRApplication(ctx context.Context, hrID, applicationID int64) (*model.Application, error) {
	jobIDs, err := s.findHRJobIDs(ctx, hrID)
	if err != nil {
		return nil, err
	}
	if len(jobIDs) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var application model.Application
	err = s.db.WithContext(ctx).Where("id = ?", applicationID).Where("job_id IN ?", jobIDs).First(&application).Error
	return &application, err
}

func (s *CandidateService) findProfilesByApplications(ctx context.Context, applications []model.Application) (map[int64]*model.CandidateProfile, error) {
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
		profile := rows[i]
		profiles[profile.UserID] = &profile
	}
	return profiles, nil
}
