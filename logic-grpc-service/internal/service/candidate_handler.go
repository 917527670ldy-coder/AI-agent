package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
)

func (s *CandidateService) GetProfile(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ProfileResponse, error) {
	var profile model.CandidateProfile
	err := s.db.WithContext(ctx).Where(&model.CandidateProfile{UserID: req.UserId}).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &recruitpb.ProfileResponse{Profile: &recruitpb.CandidateProfile{UserId: req.UserId}}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query profile failed")
	}
	return &recruitpb.ProfileResponse{Profile: toPBProfile(profile)}, nil
}

func (s *CandidateService) SaveProfile(ctx context.Context, req *recruitpb.SaveProfileRequest) (*recruitpb.MessageResponse, error) {
	profile := model.CandidateProfile{
		UserID:            req.UserId,
		RealName:          req.RealName,
		Phone:             req.Phone,
		Email:             req.Email,
		School:            req.School,
		Education:         req.Education,
		Skills:            req.Skills,
		ProjectExperience: req.ProjectExperience,
	}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		UpdateAll: true,
	}).Create(&profile).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "save profile failed")
	}
	return &recruitpb.MessageResponse{Message: "save profile success"}, nil
}

func (s *CandidateService) UploadResume(ctx context.Context, req *recruitpb.UploadResumeRequest) (*recruitpb.ResumeResponse, error) {
	if s.storage == nil {
		return nil, status.Error(codes.FailedPrecondition, "oss storage is not configured")
	}
	if req.FileSize <= 0 || len(req.Content) == 0 {
		return nil, status.Error(codes.InvalidArgument, "resume file cannot be empty")
	}
	if req.FileSize > 10*1024*1024 {
		return nil, status.Error(codes.InvalidArgument, "resume file must be smaller than 10MB")
	}

	ext := resumeExtFromName(req.FileName)
	if ext == "" || ext != strings.ToLower(req.FileType) {
		return nil, status.Error(codes.InvalidArgument, "resume file extension is invalid")
	}
	contentType, ok := allowedResumeTypes()[ext]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "only pdf, doc and docx files are allowed")
	}
	if !isValidResumeFileHeader(ext, req.Content) {
		return nil, status.Error(codes.InvalidArgument, "resume file content does not match its extension")
	}

	objectKey := fmt.Sprintf("resumes/%d/%d%s", req.UserId, time.Now().UnixNano(), ext)
	if err := s.storage.PutBytes(objectKey, req.Content, contentType); err != nil {
		return nil, status.Error(codes.Internal, "upload resume to oss failed")
	}

	resume := model.Resume{UserID: req.UserId, ObjectKey: objectKey, FileName: req.FileName, FileType: ext, FileSize: req.FileSize}
	if err := s.db.WithContext(ctx).Create(&resume).Error; err != nil {
		return nil, status.Error(codes.Internal, "save resume failed")
	}

	return &recruitpb.ResumeResponse{Resume: toPBResume(resume), Exists: true, Message: "upload resume success"}, nil
}

func (s *CandidateService) GetLatestResume(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ResumeResponse, error) {
	resume, err := s.findLatestResume(ctx, req.UserId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &recruitpb.ResumeResponse{Exists: false}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query resume failed")
	}
	return &recruitpb.ResumeResponse{Resume: toPBResume(*resume), Exists: true}, nil
}

func (s *CandidateService) GetLatestResumeURL(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ResumeURLResponse, error) {
	if s.storage == nil {
		return nil, status.Error(codes.FailedPrecondition, "oss storage is not configured")
	}

	resume, err := s.findLatestResume(ctx, req.UserId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.NotFound, "resume not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query resume failed")
	}

	url, err := s.storage.SignedGetURL(resume.ObjectKey, 10*time.Minute)
	if err != nil {
		return nil, status.Error(codes.Internal, "generate preview url failed")
	}
	return &recruitpb.ResumeURLResponse{DownloadUrl: url, FileName: resume.FileName, ExpiresIn: 600}, nil
}

func (s *CandidateService) ApplyJob(ctx context.Context, req *recruitpb.ApplyJobRequest) (*recruitpb.MessageResponse, error) {
	// 1) 获取分布式锁（防止高并发重复投递）
	lockKey := fmt.Sprintf("job:apply:%d:%d", req.CandidateId, req.JobId)
	lockValue := fmt.Sprintf("%d", time.Now().UnixNano())
	const lockTTL = 15 * time.Second

	if s.redis != nil {
		lockAcquired, err := s.redis.SetNX(ctx, lockKey, lockValue, lockTTL)
		if err != nil {
			return nil, status.Error(codes.Unavailable, "acquire apply lock failed")
		}
		if !lockAcquired {
			return nil, status.Error(codes.ResourceExhausted, "please do not submit repeatedly, try again later")
		}

		// 仅释放自己持有的锁，避免误删其他请求新拿到的锁
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _ = s.redis.DelIfValue(unlockCtx, lockKey, lockValue)
		}()
	}

	// 2) 检查用户资料是否完整
	missingFields, err := s.missingApplicationProfileFields(ctx, req.CandidateId)
	if err != nil {
		return nil, status.Error(codes.Internal, "query profile failed")
	}
	if len(missingFields) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "please complete profile fields before applying: %s", strings.Join(missingFields, ", "))
	}

	// 3) 检查岗位是否开放
	if !s.isJobOpen(ctx, req.JobId) {
		return nil, status.Error(codes.InvalidArgument, "job is not open")
	}

	// 4) 检查是否有简历
	resume, err := s.findLatestResume(ctx, req.CandidateId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.InvalidArgument, "please upload resume before applying")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query resume failed")
	}

	// 5) 获取锁后再做一次重复检查（避免竞态窗口）
	var existingApplication model.Application
	checkErr := s.db.WithContext(ctx).
		Where(&model.Application{JobID: req.JobId, CandidateID: req.CandidateId}).
		First(&existingApplication).Error
	if checkErr == nil {
		return nil, status.Error(codes.AlreadyExists, "you have already applied this job")
	}
	if !errors.Is(checkErr, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.Internal, "check application failed")
	}

	// 6) 写入投递记录
	application := model.Application{JobID: req.JobId, CandidateID: req.CandidateId, ResumeID: resume.ID, Status: "submitted"}
	err = s.db.WithContext(ctx).Create(&application).Error
	if isDuplicateEntry(err) {
		return nil, status.Error(codes.AlreadyExists, "you have already applied this job")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "apply job failed")
	}

	return &recruitpb.MessageResponse{Message: "apply job success"}, nil
}

func (s *CandidateService) ListMyApplications(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ApplicationListResponse, error) {
	var applications []model.Application
	err := s.db.WithContext(ctx).
		Preload("Job").
		Preload("Resume").
		Where(&model.Application{CandidateID: req.UserId}).
		Order("id DESC").
		Find(&applications).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "query applications failed")
	}

	for i := range applications {
		fillApplicationView(&applications[i], nil)
	}
	return &recruitpb.ApplicationListResponse{Applications: toPBApplications(applications)}, nil
}

func (s *CandidateService) ListHRApplications(ctx context.Context, req *recruitpb.HRApplicationFilterRequest) (*recruitpb.ApplicationListResponse, error) {
	jobIDs, err := s.findHRJobIDs(ctx, req.HrId)
	if err != nil {
		return nil, status.Error(codes.Internal, "query jobs failed")
	}
	if len(jobIDs) == 0 {
		return &recruitpb.ApplicationListResponse{Applications: []*recruitpb.Application{}}, nil
	}

	var applications []model.Application
	err = s.db.WithContext(ctx).
		Preload("Job").
		Preload("Candidate").
		Preload("Resume").
		Where("job_id IN ?", jobIDs).
		Order("id DESC").
		Find(&applications).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "query applications failed")
	}

	profiles, err := s.findProfilesByApplications(ctx, applications)
	if err != nil {
		return nil, status.Error(codes.Internal, "query profiles failed")
	}

	filtered := make([]model.Application, 0, len(applications))
	for i := range applications {
		profile := profiles[applications[i].CandidateID]
		fillApplicationView(&applications[i], profile)
		if matchApplicationFilters(req, applications[i]) {
			filtered = append(filtered, applications[i])
		}
	}
	return &recruitpb.ApplicationListResponse{Applications: toPBApplications(filtered)}, nil
}

func (s *CandidateService) UpdateApplicationStatus(ctx context.Context, req *recruitpb.UpdateApplicationStatusRequest) (*recruitpb.MessageResponse, error) {
	if req.Status != "submitted" && req.Status != "viewed" && req.Status != "interview" && req.Status != "rejected" {
		return nil, status.Error(codes.InvalidArgument, "invalid application status")
	}

	application, err := s.findHRApplication(ctx, req.HrId, req.ApplicationId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.NotFound, "application not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query application failed")
	}

	if !canUpdateApplicationStatus(application.Status, req.Status) {
		return nil, status.Error(codes.FailedPrecondition, "application status cannot move backward")
	}
	if req.Status == "viewed" && s.hasInterviewForApplication(ctx, application.ID) {
		return nil, status.Error(codes.FailedPrecondition, "application already has interview record")
	}

	if err := s.db.WithContext(ctx).Model(application).Update("status", req.Status).Error; err != nil {
		return nil, status.Error(codes.Internal, "update application status failed")
	}
	return &recruitpb.MessageResponse{Message: "update application status success"}, nil
}

func (s *CandidateService) GetApplicationResumeURL(ctx context.Context, req *recruitpb.OwnerResourceRequest) (*recruitpb.ResumeURLResponse, error) {
	if s.storage == nil {
		return nil, status.Error(codes.FailedPrecondition, "oss storage is not configured")
	}

	application, err := s.findHRApplication(ctx, req.OwnerId, req.Id)
	if errors.Is(err, gorm.ErrRecordNotFound) || application.ResumeID == 0 {
		return nil, status.Error(codes.NotFound, "resume not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query application failed")
	}

	var resume model.Resume
	if err := s.db.WithContext(ctx).First(&resume, application.ResumeID).Error; err != nil {
		return nil, status.Error(codes.NotFound, "resume not found")
	}

	url, err := s.storage.SignedGetURL(resume.ObjectKey, 10*time.Minute)
	if err != nil {
		return nil, status.Error(codes.Internal, "generate download url failed")
	}
	return &recruitpb.ResumeURLResponse{DownloadUrl: url, FileName: resume.FileName, ExpiresIn: 600}, nil
}
