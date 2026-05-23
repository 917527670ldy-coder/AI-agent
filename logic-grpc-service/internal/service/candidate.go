package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/storage"
)

type CandidateService struct {
	recruitpb.UnimplementedCandidateServiceServer
	db      *gorm.DB
	storage *storage.OSSStorage
}

// NewCandidateService 创建候选人业务服务，注入数据库和 OSS 存储能力。
func NewCandidateService(db *gorm.DB, ossStorage *storage.OSSStorage) *CandidateService {
	return &CandidateService{db: db, storage: ossStorage}
}

// GetProfile 查询候选人的结构化个人资料；没有资料时返回空资料对象。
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

// SaveProfile 保存或更新候选人的结构化资料。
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

// UploadResume 校验简历文件并上传到私有 OSS，同时把文件元信息保存到 MySQL。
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

	resume := model.Resume{
		UserID:    req.UserId,
		ObjectKey: objectKey,
		FileName:  req.FileName,
		FileType:  ext,
		FileSize:  req.FileSize,
	}
	if err := s.db.WithContext(ctx).Create(&resume).Error; err != nil {
		return nil, status.Error(codes.Internal, "save resume failed")
	}

	return &recruitpb.ResumeResponse{
		Resume:  toPBResume(resume),
		Exists:  true,
		Message: "upload resume success",
	}, nil
}

// GetLatestResume 查询候选人最新上传的一份简历。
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

// GetLatestResumeURL 为候选人自己的最新简历生成临时签名预览链接。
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

// ApplyJob 校验候选人资料、岗位状态和简历后创建投递记录。
func (s *CandidateService) ApplyJob(ctx context.Context, req *recruitpb.ApplyJobRequest) (*recruitpb.MessageResponse, error) {
	missingFields, err := s.missingApplicationProfileFields(ctx, req.CandidateId)
	if err != nil {
		return nil, status.Error(codes.Internal, "query profile failed")
	}
	if len(missingFields) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "please complete profile fields before applying: %s", strings.Join(missingFields, ", "))
	}
	if !s.isJobOpen(ctx, req.JobId) {
		return nil, status.Error(codes.InvalidArgument, "job is not open")
	}

	resume, err := s.findLatestResume(ctx, req.CandidateId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.InvalidArgument, "please upload resume before applying")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query resume failed")
	}

	application := model.Application{
		JobID:       req.JobId,
		CandidateID: req.CandidateId,
		ResumeID:    resume.ID,
		Status:      "submitted",
	}
	err = s.db.WithContext(ctx).Create(&application).Error
	if isDuplicateEntry(err) {
		return nil, status.Error(codes.AlreadyExists, "you have already applied this job")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "apply job failed")
	}

	return &recruitpb.MessageResponse{Message: "apply job success"}, nil
}

// ListMyApplications 查询候选人自己的全部投递记录。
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

// ListHRApplications 查询当前 HR 名下岗位收到的投递，并按筛选条件过滤。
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

// UpdateApplicationStatus 按业务流转规则更新投递状态。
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

// GetApplicationResumeURL 校验 HR 权限后，为候选人简历生成临时签名访问链接。
func (s *CandidateService) GetApplicationResumeURL(ctx context.Context, req *recruitpb.OwnerResourceRequest) (*recruitpb.ResumeURLResponse, error) {
	if s.storage == nil {
		return nil, status.Error(codes.FailedPrecondition, "oss storage is not configured")
	}

	application, err := s.findHRApplication(ctx, req.OwnerId, req.Id) // HR 只能查看自己岗位下的申请记录。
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

	// 生成一个 10 分钟有效的签名链接，前端不能拿到永久文件地址。
	url, err := s.storage.SignedGetURL(resume.ObjectKey, 10*time.Minute)
	if err != nil {
		return nil, status.Error(codes.Internal, "generate download url failed")
	}
	return &recruitpb.ResumeURLResponse{DownloadUrl: url, FileName: resume.FileName, ExpiresIn: 600}, nil
}

// findLatestResume 查询某个候选人最新上传的简历。
func (s *CandidateService) findLatestResume(ctx context.Context, userID int64) (*model.Resume, error) {
	var resume model.Resume
	if err := s.db.WithContext(ctx).Where(&model.Resume{UserID: userID}).Order("id DESC").First(&resume).Error; err != nil {
		return nil, err
	}
	return &resume, nil
}

// hasInterviewForApplication 判断某条投递是否已经生成过面试记录。
func (s *CandidateService) hasInterviewForApplication(ctx context.Context, applicationID int64) bool {
	var count int64
	s.db.WithContext(ctx).Model(&model.Interview{}).
		Where(&model.Interview{ApplicationID: applicationID}).
		Count(&count)
	return count > 0
}

// canUpdateApplicationStatus 判断投递状态是否允许从 current 流转到 next。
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

// missingApplicationProfileFields 返回投递前还没有补齐的资料字段。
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

// isJobOpen 判断岗位是否处于招聘中，避免候选人投递已下架岗位。
func (s *CandidateService) isJobOpen(ctx context.Context, jobID int64) bool {
	var count int64
	s.db.WithContext(ctx).Model(&model.Job{}).
		Where(&model.Job{ID: jobID, Status: "open"}).
		Count(&count)
	return count > 0
}

// findHRJobIDs 查询某个 HR 发布过的全部岗位 ID。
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

// findHRApplication 查询当前 HR 名下某条投递，用于防止越权访问。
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

// findProfilesByApplications 批量查询投递列表中涉及的候选人资料。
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

// toPBProfile 把数据库里的候选人资料模型转换成 gRPC 返回结构。
func toPBProfile(profile model.CandidateProfile) *recruitpb.CandidateProfile {
	return &recruitpb.CandidateProfile{
		Id:                profile.ID,
		UserId:            profile.UserID,
		Username:          profile.Username,
		RealName:          profile.RealName,
		Phone:             profile.Phone,
		Email:             profile.Email,
		School:            profile.School,
		Education:         profile.Education,
		Skills:            profile.Skills,
		ProjectExperience: profile.ProjectExperience,
	}
}

// toPBResume 把数据库里的简历模型转换成 gRPC 返回结构。
func toPBResume(resume model.Resume) *recruitpb.Resume {
	return &recruitpb.Resume{
		Id:        resume.ID,
		UserId:    resume.UserID,
		ObjectKey: resume.ObjectKey,
		FileName:  resume.FileName,
		FileType:  resume.FileType,
		FileSize:  resume.FileSize,
		CreatedAt: formatTime(resume.CreatedAt),
	}
}

// toPBApplication 把投递记录和补充展示字段转换成前端需要的 gRPC 结构。
func toPBApplication(app model.Application) *recruitpb.Application {
	return &recruitpb.Application{
		Id:                app.ID,
		JobId:             app.JobID,
		CandidateId:       app.CandidateID,
		ResumeId:          app.ResumeID,
		Status:            app.Status,
		CreatedAt:         formatTime(app.CreatedAt),
		UpdatedAt:         formatTime(app.UpdatedAt),
		JobTitle:          app.JobTitle,
		JobLocation:       app.JobLocation,
		JobSalary:         app.JobSalary,
		CandidateUsername: app.CandidateUsername,
		RealName:          app.RealName,
		Phone:             app.Phone,
		Email:             app.Email,
		School:            app.School,
		Education:         app.Education,
		Skills:            app.Skills,
		ProjectExperience: app.ProjectExperience,
		ResumeFileName:    app.ResumeFileName,
	}
}

// toPBApplications 批量转换投递记录列表。
func toPBApplications(applications []model.Application) []*recruitpb.Application {
	result := make([]*recruitpb.Application, 0, len(applications))
	for _, app := range applications {
		result = append(result, toPBApplication(app))
	}
	return result
}

// fillApplicationView 把岗位、候选人、简历等关联信息补到投递展示字段里。
func fillApplicationView(app *model.Application, profile *model.CandidateProfile) {
	app.JobTitle = app.Job.Title
	app.JobLocation = app.Job.Location
	app.JobSalary = app.Job.Salary
	app.CandidateUsername = app.Candidate.Username
	app.ResumeFileName = app.Resume.FileName

	if profile == nil {
		return
	}
	app.RealName = profile.RealName
	app.Phone = profile.Phone
	app.Email = profile.Email
	app.School = profile.School
	app.Education = profile.Education
	app.Skills = profile.Skills
	app.ProjectExperience = profile.ProjectExperience
}

// matchApplicationFilters 判断某条投递是否满足 HR 看板的筛选条件。
func matchApplicationFilters(req *recruitpb.HRApplicationFilterRequest, app model.Application) bool {
	if strings.TrimSpace(req.Status) != "" && app.Status != req.Status {
		return false
	}
	if strings.TrimSpace(req.Education) != "" && app.Education != req.Education {
		return false
	}
	if req.JobId > 0 && app.JobID != req.JobId {
		return false
	}

	keyword := strings.ToLower(strings.TrimSpace(req.Keyword))
	if keyword == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		app.JobTitle,
		app.CandidateUsername,
		app.RealName,
		app.Phone,
		app.Email,
		app.School,
		app.Education,
		app.Skills,
		app.ProjectExperience,
		strconv.FormatInt(app.JobID, 10),
	}, " "))
	return strings.Contains(haystack, keyword)
}

// allowedResumeTypes 定义系统允许上传的简历文件后缀和对应 MIME 类型。
func allowedResumeTypes() map[string]string {
	return map[string]string{
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
}

// isValidResumeFileHeader 根据文件头特征确认上传内容确实像对应类型的简历文件。
func isValidResumeFileHeader(ext string, content []byte) bool {
	switch ext {
	case ".pdf":
		return bytes.HasPrefix(content, []byte("%PDF-"))
	case ".doc":
		return len(content) >= 8 && bytes.Equal(content[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	case ".docx":
		return bytes.HasPrefix(content, []byte("PK")) &&
			bytes.Contains(content, []byte("[Content_Types].xml")) &&
			bytes.Contains(content, []byte("word/"))
	default:
		return false
	}
}

// resumeExtFromName 从文件名中提取小写后缀，用于校验简历类型。
func resumeExtFromName(fileName string) string {
	return strings.ToLower(filepath.Ext(fileName))
}

// isDuplicateEntry 判断 MySQL 错误是否为唯一键冲突。
func isDuplicateEntry(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *driver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
