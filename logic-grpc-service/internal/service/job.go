package service

import (
	"context"
	"errors"
	"strings"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type JobService struct {
	recruitpb.UnimplementedJobServiceServer
	db *gorm.DB
}

// NewJobService 创建岗位业务服务，注入数据库连接。
func NewJobService(db *gorm.DB) *JobService {
	return &JobService{db: db}
}

// CreateJob 校验 HR 提交的岗位信息，并创建一条招聘中岗位。
func (s *JobService) CreateJob(ctx context.Context, req *recruitpb.CreateJobRequest) (*recruitpb.JobResponse, error) {
	if req.HrId <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid hr id")
	}
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Description) == "" || strings.TrimSpace(req.Requirements) == "" {
		return nil, status.Error(codes.InvalidArgument, "title, description and requirements are required")
	}

	job := model.Job{
		HRID:         req.HrId,
		Title:        strings.TrimSpace(req.Title),
		Description:  req.Description,
		Requirements: req.Requirements,
		Location:     req.Location,
		Salary:       req.Salary,
		Status:       "open",
	}
	if err := s.db.WithContext(ctx).Create(&job).Error; err != nil {
		return nil, status.Error(codes.Internal, "create job failed")
	}

	return &recruitpb.JobResponse{Job: toPBJob(job), Message: "create job success"}, nil
}

// ListMyJobs 查询当前 HR 自己发布过的全部岗位。
func (s *JobService) ListMyJobs(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.JobListResponse, error) {
	var jobs []model.Job
	if err := s.db.WithContext(ctx).Where(&model.Job{HRID: req.UserId}).Order("id DESC").Find(&jobs).Error; err != nil {
		return nil, status.Error(codes.Internal, "query jobs failed")
	}
	return &recruitpb.JobListResponse{Jobs: toPBJobs(jobs)}, nil
}

// ListPublicJobs 查询候选人端可见的招聘中岗位。
func (s *JobService) ListPublicJobs(ctx context.Context, req *recruitpb.Empty) (*recruitpb.JobListResponse, error) {
	var jobs []model.Job
	if err := s.db.WithContext(ctx).Where(&model.Job{Status: "open"}).Order("id DESC").Find(&jobs).Error; err != nil {
		return nil, status.Error(codes.Internal, "query jobs failed")
	}
	return &recruitpb.JobListResponse{Jobs: toPBJobs(jobs)}, nil
}

// GetPublicJob 查询某个公开岗位详情，只允许返回招聘中的岗位。
func (s *JobService) GetPublicJob(ctx context.Context, req *recruitpb.IDRequest) (*recruitpb.JobResponse, error) {
	var job model.Job
	err := s.db.WithContext(ctx).Where(&model.Job{ID: req.Id, Status: "open"}).First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.NotFound, "job not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query job failed")
	}
	return &recruitpb.JobResponse{Job: toPBJob(job)}, nil
}

// UpdateJob 校验岗位归属后，更新岗位内容和上下架状态。
func (s *JobService) UpdateJob(ctx context.Context, req *recruitpb.UpdateJobRequest) (*recruitpb.MessageResponse, error) {
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Description) == "" || strings.TrimSpace(req.Requirements) == "" {
		return nil, status.Error(codes.InvalidArgument, "title, description and requirements are required")
	}

	jobStatus := req.Status
	if jobStatus == "" {
		jobStatus = "open"
	}
	if jobStatus != "open" && jobStatus != "closed" {
		return nil, status.Error(codes.InvalidArgument, "status must be open or closed")
	}

	result := s.db.WithContext(ctx).Model(&model.Job{}).
		Where(&model.Job{ID: req.Id, HRID: req.HrId}).
		Updates(model.Job{
			Title:        strings.TrimSpace(req.Title),
			Description:  req.Description,
			Requirements: req.Requirements,
			Location:     req.Location,
			Salary:       req.Salary,
			Status:       jobStatus,
		})
	if result.Error != nil {
		return nil, status.Error(codes.Internal, "update job failed")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "job not found")
	}
	return &recruitpb.MessageResponse{Message: "update job success"}, nil
}

// CloseJob 校验岗位归属后，把岗位状态改为下架。
func (s *JobService) CloseJob(ctx context.Context, req *recruitpb.OwnerResourceRequest) (*recruitpb.MessageResponse, error) {
	result := s.db.WithContext(ctx).Model(&model.Job{}).
		Where(&model.Job{ID: req.Id, HRID: req.OwnerId}).
		Update("status", "closed")
	if result.Error != nil {
		return nil, status.Error(codes.Internal, "close job failed")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "job not found")
	}
	return &recruitpb.MessageResponse{Message: "close job success"}, nil
}

// toPBJob 把数据库岗位模型转换成 gRPC 返回结构。
func toPBJob(job model.Job) *recruitpb.Job {
	return &recruitpb.Job{
		Id:           job.ID,
		HrId:         job.HRID,
		Title:        job.Title,
		Description:  job.Description,
		Requirements: job.Requirements,
		Location:     job.Location,
		Salary:       job.Salary,
		Status:       job.Status,
		CreatedAt:    formatTime(job.CreatedAt),
		UpdatedAt:    formatTime(job.UpdatedAt),
	}
}

// toPBJobs 批量转换岗位列表。
func toPBJobs(jobs []model.Job) []*recruitpb.Job {
	result := make([]*recruitpb.Job, 0, len(jobs))
	for _, job := range jobs {
		result = append(result, toPBJob(job))
	}
	return result
}
