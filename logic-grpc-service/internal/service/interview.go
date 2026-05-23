package service

import (
	"context"
	"errors"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type InterviewService struct {
	recruitpb.UnimplementedInterviewServiceServer
	db *gorm.DB
}

// NewInterviewService 创建面试业务服务，注入数据库连接。
func NewInterviewService(db *gorm.DB) *InterviewService {
	return &InterviewService{db: db}
}

// CreateInterview 为某条投递创建面试安排，并把投递状态同步为 interview。
func (s *InterviewService) CreateInterview(ctx context.Context, req *recruitpb.CreateInterviewRequest) (*recruitpb.IDResponse, error) {
	if req.Mode != "online" && req.Mode != "offline" {
		return nil, status.Error(codes.InvalidArgument, "mode must be online or offline")
	}

	interviewTime, err := parseInterviewTime(req.InterviewTime)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid interview_time, use RFC3339 or 2006-01-02 15:04 format")
	}

	application, err := s.findHRApplicationWithJob(ctx, req.HrId, req.ApplicationId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.NotFound, "application not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query application failed")
	}
	if application.Status == "rejected" {
		return nil, status.Error(codes.FailedPrecondition, "rejected application cannot create interview")
	}

	interview := model.Interview{
		ApplicationID: req.ApplicationId,
		JobID:         application.JobID,
		HRID:          req.HrId,
		CandidateID:   application.CandidateID,
		InterviewTime: interviewTime,
		Mode:          req.Mode,
		Location:      req.Location,
		Note:          req.Note,
		Status:        "scheduled",
	}
	if err := s.db.WithContext(ctx).Create(&interview).Error; err != nil {
		return nil, status.Error(codes.Internal, "create interview failed")
	}

	s.db.WithContext(ctx).Model(&model.Application{}).
		Where(&model.Application{ID: req.ApplicationId}).
		Update("status", "interview")

	return &recruitpb.IDResponse{Id: interview.ID, Message: "create interview success"}, nil
}

// ListHRInterviews 查询当前 HR 创建过的所有面试安排。
func (s *InterviewService) ListHRInterviews(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.InterviewListResponse, error) {
	var interviews []model.Interview
	err := s.db.WithContext(ctx).
		Preload("Job").
		Preload("Candidate").
		Where(&model.Interview{HRID: req.UserId}).
		Order("interview_time DESC").
		Find(&interviews).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "query interviews failed")
	}
	s.fillInterviewViews(ctx, interviews)
	return &recruitpb.InterviewListResponse{Interviews: toPBInterviews(interviews)}, nil
}

// ListCandidateInterviews 查询候选人收到的所有面试邀请。
func (s *InterviewService) ListCandidateInterviews(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.InterviewListResponse, error) {
	var interviews []model.Interview
	err := s.db.WithContext(ctx).
		Preload("Job").
		Preload("Candidate").
		Where(&model.Interview{CandidateID: req.UserId}).
		Order("interview_time DESC").
		Find(&interviews).Error
	if err != nil {
		return nil, status.Error(codes.Internal, "query interviews failed")
	}
	s.fillInterviewViews(ctx, interviews)
	return &recruitpb.InterviewListResponse{Interviews: toPBInterviews(interviews)}, nil
}

// UpdateInterviewStatus 按 HR/候选人权限和终态规则更新面试状态。
func (s *InterviewService) UpdateInterviewStatus(ctx context.Context, req *recruitpb.UpdateInterviewStatusRequest) (*recruitpb.MessageResponse, error) {
	if req.Status != "scheduled" && req.Status != "accepted" && req.Status != "rejected" && req.Status != "done" && req.Status != "cancelled" {
		return nil, status.Error(codes.InvalidArgument, "invalid interview status")
	}

	var interview model.Interview
	err := s.db.WithContext(ctx).Where(&model.Interview{ID: req.InterviewId}).First(&interview).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.NotFound, "interview not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query interview failed")
	}

	if interview.Status == "done" || interview.Status == "cancelled" || interview.Status == "rejected" {
		return nil, status.Error(codes.FailedPrecondition, "interview is already closed")
	}

	isHR := interview.HRID == req.HrId
	isCandidate := interview.CandidateID == req.HrId
	if !isHR && !isCandidate {
		return nil, status.Error(codes.NotFound, "interview not found")
	}

	if isCandidate && req.Status != "accepted" && req.Status != "rejected" {
		return nil, status.Error(codes.PermissionDenied, "candidate can only accept or reject interview")
	}
	if isCandidate && interview.Status != "scheduled" {
		return nil, status.Error(codes.FailedPrecondition, "candidate response has already been recorded")
	}
	if isHR && (req.Status == "accepted" || req.Status == "rejected") {
		return nil, status.Error(codes.PermissionDenied, "hr cannot set candidate response directly")
	}

	if err := s.db.WithContext(ctx).Model(&interview).Update("status", req.Status).Error; err != nil {
		return nil, status.Error(codes.Internal, "update interview status failed")
	}

	return &recruitpb.MessageResponse{Message: "update interview status success"}, nil
}

// findHRApplicationWithJob 查询 HR 名下的投递并预加载岗位，用于防止越权安排面试。
func (s *InterviewService) findHRApplicationWithJob(ctx context.Context, hrID, applicationID int64) (*model.Application, error) {
	var application model.Application
	err := s.db.WithContext(ctx).
		Preload("Job").
		Where(&model.Application{ID: applicationID}).
		First(&application).Error
	if err != nil {
		return nil, err
	}
	if application.Job.HRID != hrID {
		return nil, gorm.ErrRecordNotFound
	}
	return &application, nil
}

// fillInterviewViews 补齐面试列表展示所需的岗位和候选人资料。
func (s *InterviewService) fillInterviewViews(ctx context.Context, interviews []model.Interview) {
	if len(interviews) == 0 {
		return
	}

	candidateIDs := make([]int64, 0, len(interviews))
	seen := map[int64]bool{}
	for _, interview := range interviews {
		if !seen[interview.CandidateID] {
			candidateIDs = append(candidateIDs, interview.CandidateID)
			seen[interview.CandidateID] = true
		}
	}

	profiles := map[int64]model.CandidateProfile{}
	var rows []model.CandidateProfile
	if err := s.db.WithContext(ctx).Where("user_id IN ?", candidateIDs).Find(&rows).Error; err == nil {
		for _, profile := range rows {
			profiles[profile.UserID] = profile
		}
	}

	for i := range interviews {
		interviews[i].JobTitle = interviews[i].Job.Title
		profile := profiles[interviews[i].CandidateID]
		if profile.RealName != "" {
			interviews[i].CandidateName = profile.RealName
		} else {
			interviews[i].CandidateName = interviews[i].Candidate.Username
		}
		interviews[i].CandidatePhone = profile.Phone
		interviews[i].CandidateEmail = profile.Email
	}
}

// toPBInterview 把数据库面试模型转换成 gRPC 返回结构。
func toPBInterview(interview model.Interview) *recruitpb.Interview {
	return &recruitpb.Interview{
		Id:             interview.ID,
		ApplicationId:  interview.ApplicationID,
		JobId:          interview.JobID,
		HrId:           interview.HRID,
		CandidateId:    interview.CandidateID,
		InterviewTime:  formatTime(interview.InterviewTime),
		Mode:           interview.Mode,
		Location:       interview.Location,
		Note:           interview.Note,
		Status:         interview.Status,
		JobTitle:       interview.JobTitle,
		CandidateName:  interview.CandidateName,
		CandidatePhone: interview.CandidatePhone,
		CandidateEmail: interview.CandidateEmail,
	}
}

// toPBInterviews 批量转换面试列表。
func toPBInterviews(interviews []model.Interview) []*recruitpb.Interview {
	result := make([]*recruitpb.Interview, 0, len(interviews))
	for _, interview := range interviews {
		result = append(result, toPBInterview(interview))
	}
	return result
}
