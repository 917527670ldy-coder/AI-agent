package handler

import (
	"net/http"

	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
)

type InterviewHandler struct {
	logic *logicclient.InterviewClient
}

// NewInterviewHandler 创建面试 HTTP 处理器，内部调用 Logic 面试服务。
func NewInterviewHandler(logic *logicclient.InterviewClient) *InterviewHandler {
	return &InterviewHandler{logic: logic}
}

type interviewRequest struct {
	ApplicationID int64  `json:"application_id" binding:"required"`
	InterviewTime string `json:"interview_time" binding:"required"`
	Mode          string `json:"mode" binding:"required"`
	Location      string `json:"location"`
	Note          string `json:"note"`
}

type interviewStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// Create 接收 HR 安排面试请求，并转发到 Logic 创建面试记录。
func (h *InterviewHandler) Create(c *gin.Context) {
	var req interviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.CreateInterview(c.Request.Context(), &recruitpb.CreateInterviewRequest{
		HrId:          c.GetInt64("user_id"),
		ApplicationId: req.ApplicationID,
		InterviewTime: req.InterviewTime,
		Mode:          req.Mode,
		Location:      req.Location,
		Note:          req.Note,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message, "id": resp.Id})
}

// ListHRInterviews 查询当前 HR 管理的面试安排。
func (h *InterviewHandler) ListHRInterviews(c *gin.Context) {
	resp, err := h.logic.ListHRInterviews(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"interviews": resp.Interviews})
}

// ListCandidateInterviews 查询当前候选人收到的面试邀请。
func (h *InterviewHandler) ListCandidateInterviews(c *gin.Context) {
	resp, err := h.logic.ListCandidateInterviews(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"interviews": resp.Interviews})
}

// UpdateStatus 让 HR 更新面试状态，例如完成或取消。
func (h *InterviewHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	var req interviewStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.UpdateInterviewStatus(c.Request.Context(), &recruitpb.UpdateInterviewStatusRequest{
		HrId:        c.GetInt64("user_id"),
		InterviewId: id,
		Status:      req.Status,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// CandidateUpdateStatus 让候选人接受或拒绝面试邀请。
func (h *InterviewHandler) CandidateUpdateStatus(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	var req interviewStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != "accepted" && req.Status != "rejected" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "candidate can only accept or reject interview"})
		return
	}

	resp, err := h.logic.UpdateInterviewStatus(c.Request.Context(), &recruitpb.UpdateInterviewStatusRequest{
		HrId:        c.GetInt64("user_id"),
		InterviewId: id,
		Status:      req.Status,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}
