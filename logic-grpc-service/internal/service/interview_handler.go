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

	interview := model.Interview{ApplicationID: req.ApplicationId, JobID: application.JobID, HRID: req.HrId, CandidateID: application.CandidateID, InterviewTime: interviewTime, Mode: req.Mode, Location: req.Location, Note: req.Note, Status: "scheduled"}
	if err := s.db.WithContext(ctx).Create(&interview).Error; err != nil {
		return nil, status.Error(codes.Internal, "create interview failed")
	}

	s.db.WithContext(ctx).Model(&model.Application{}).
		Where(&model.Application{ID: req.ApplicationId}).
		Update("status", "interview")

	return &recruitpb.IDResponse{Id: interview.ID, Message: "create interview success"}, nil
}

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

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&interview).Update("status", req.Status).Error; err != nil {
			return err
		}
		if err := syncApplicationStatusByInterviewStatus(tx, interview.ApplicationID, req.Status, isCandidate); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, status.Error(codes.Internal, "update interview status failed")
	}

	return &recruitpb.MessageResponse{Message: "update interview status success"}, nil
}

func syncApplicationStatusByInterviewStatus(tx *gorm.DB, applicationID int64, interviewStatus string, byCandidate bool) error {
	var nextStatus string
	switch interviewStatus {
	case "scheduled", "accepted":
		nextStatus = "interview"
	case "cancelled":
		// HR 取消面试后，投递状态回退为已查看，避免候选人页继续显示“进入面试”
		nextStatus = "viewed"
	case "rejected":
		// 候选人拒绝面试不等于简历不合适，回退为已查看状态。
		// （HR 不能直接设置 rejected，见上方权限校验）
		if byCandidate {
			nextStatus = "viewed"
		}
	}
	if nextStatus == "" {
		return nil
	}
	return tx.Model(&model.Application{}).
		Where("id = ?", applicationID).
		Update("status", nextStatus).Error
}
