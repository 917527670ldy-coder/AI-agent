package service

import (
	"bytes"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	driver "github.com/go-sql-driver/mysql"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
)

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

func toPBApplications(applications []model.Application) []*recruitpb.Application {
	result := make([]*recruitpb.Application, 0, len(applications))
	for _, app := range applications {
		result = append(result, toPBApplication(app))
	}
	return result
}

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

func allowedResumeTypes() map[string]string {
	return map[string]string{
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
}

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

func resumeExtFromName(fileName string) string {
	return strings.ToLower(filepath.Ext(fileName))
}

func isDuplicateEntry(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *driver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
