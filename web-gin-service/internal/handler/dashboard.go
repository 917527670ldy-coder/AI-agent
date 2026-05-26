package handler

import (
	"net/http"
	"strings"

	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
)

type DashboardHandler struct {
	job       *logicclient.JobClient
	candidate *logicclient.CandidateClient
	interview *logicclient.InterviewClient
}

func NewDashboardHandler(job *logicclient.JobClient, candidate *logicclient.CandidateClient, interview *logicclient.InterviewClient) *DashboardHandler {
	return &DashboardHandler{
		job:       job,
		candidate: candidate,
		interview: interview,
	}
}

func (h *DashboardHandler) HRSummary(c *gin.Context) {
	userID := c.GetInt64("user_id")

	jobsResp, err := h.job.ListMyJobs(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	appsResp, err := h.candidate.ListHRApplications(c.Request.Context(), &recruitpb.HRApplicationFilterRequest{HrId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	interviewsResp, err := h.interview.ListHRInterviews(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"metrics": gin.H{
			"jobs_total":             len(jobsResp.GetJobs()),
			"jobs_open":              countJobsByStatus(jobsResp.GetJobs(), "open"),
			"applications_total":     len(appsResp.GetApplications()),
			"applications_interview": countApplicationByStatus(appsResp.GetApplications(), "interview"),
			"interviews_pending":     countInterviewByStatus(interviewsResp.GetInterviews(), "scheduled", "accepted"),
		},
	})
}

func (h *DashboardHandler) CandidateSummary(c *gin.Context) {
	userID := c.GetInt64("user_id")

	jobsResp, err := h.job.ListPublicJobs(c.Request.Context())
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	appsResp, err := h.candidate.ListMyApplications(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	interviewsResp, err := h.interview.ListCandidateInterviews(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	profileResp, err := h.candidate.GetProfile(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	resumeResp, err := h.candidate.GetLatestResume(c.Request.Context(), &recruitpb.UserIDRequest{UserId: userID})
	if err != nil {
		respondGRPCError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"metrics": gin.H{
			"open_jobs":                 len(jobsResp.GetJobs()),
			"applications_total":        len(appsResp.GetApplications()),
			"interviews_pending":        countInterviewByStatus(interviewsResp.GetInterviews(), "scheduled"),
			"profile_completeness":      profileCompleteness(profileResp.GetProfile(), resumeResp.GetExists()),
			"resume_uploaded":           resumeResp.GetExists(),
			"applications_in_interview": countApplicationByStatus(appsResp.GetApplications(), "interview"),
		},
	})
}

func countJobsByStatus(jobs []*recruitpb.Job, status string) int {
	count := 0
	for _, item := range jobs {
		if item.GetStatus() == status {
			count++
		}
	}
	return count
}

func countApplicationByStatus(items []*recruitpb.Application, status string) int {
	count := 0
	for _, item := range items {
		if item.GetStatus() == status {
			count++
		}
	}
	return count
}

func countInterviewByStatus(items []*recruitpb.Interview, statuses ...string) int {
	allowed := make(map[string]struct{}, len(statuses))
	for _, status := range statuses {
		allowed[status] = struct{}{}
	}
	count := 0
	for _, item := range items {
		if _, ok := allowed[item.GetStatus()]; ok {
			count++
		}
	}
	return count
}

func profileCompleteness(profile *recruitpb.CandidateProfile, hasResume bool) int {
	fields := []string{
		profile.GetRealName(),
		profile.GetPhone(),
		profile.GetEmail(),
		profile.GetSchool(),
		profile.GetEducation(),
		profile.GetSkills(),
		profile.GetProjectExperience(),
	}
	filled := 0
	for _, item := range fields {
		if strings.TrimSpace(item) != "" {
			filled++
		}
	}
	if hasResume {
		filled++
	}
	return filled * 100 / 8
}
