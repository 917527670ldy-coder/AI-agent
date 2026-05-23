package handler

import (
	"net/http"
	"strconv"

	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
)

type JobHandler struct {
	logic *logicclient.JobClient
}

// NewJobHandler 创建岗位 HTTP 处理器，内部通过 gRPC 调用 Logic 岗位服务。
func NewJobHandler(logic *logicclient.JobClient) *JobHandler {
	return &JobHandler{logic: logic}
}

type jobRequest struct {
	Title        string `json:"title" binding:"required,min=2,max=100"`
	Description  string `json:"description" binding:"required"`
	Requirements string `json:"requirements" binding:"required"`
	Location     string `json:"location"`
	Salary       string `json:"salary"`
	Status       string `json:"status"`
}

// Create 接收 HR 发布岗位的 HTTP 请求，并转发到 Logic 创建岗位。
func (h *JobHandler) Create(c *gin.Context) {
	var req jobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.CreateJob(c.Request.Context(), &recruitpb.CreateJobRequest{
		HrId:         c.GetInt64("user_id"),
		Title:        req.Title,
		Description:  req.Description,
		Requirements: req.Requirements,
		Location:     req.Location,
		Salary:       req.Salary,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message, "id": resp.Job.Id})
}

// ListMyJobs 查询当前 HR 自己发布的岗位列表。
func (h *JobHandler) ListMyJobs(c *gin.Context) {
	resp, err := h.logic.ListMyJobs(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": resp.Jobs})
}

// ListPublicJobs 查询候选人端可浏览的公开岗位列表。
func (h *JobHandler) ListPublicJobs(c *gin.Context) {
	resp, err := h.logic.ListPublicJobs(c.Request.Context())
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": resp.Jobs})
}

// GetPublicJob 查询候选人端某个公开岗位详情。
func (h *JobHandler) GetPublicJob(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	resp, err := h.logic.GetPublicJob(c.Request.Context(), &recruitpb.IDRequest{Id: id})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": resp.Job})
}

// Update 接收 HR 编辑岗位请求，并校验岗位归属后更新。
func (h *JobHandler) Update(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	var req jobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.UpdateJob(c.Request.Context(), &recruitpb.UpdateJobRequest{
		Id:           id,
		HrId:         c.GetInt64("user_id"),
		Title:        req.Title,
		Description:  req.Description,
		Requirements: req.Requirements,
		Location:     req.Location,
		Salary:       req.Salary,
		Status:       req.Status,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// Close 接收 HR 下架岗位请求，并转发到 Logic 更新岗位状态。
func (h *JobHandler) Close(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	resp, err := h.logic.CloseJob(c.Request.Context(), &recruitpb.OwnerResourceRequest{
		OwnerId: c.GetInt64("user_id"),
		Id:      id,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// parseIDParam 从路由参数中读取正整数 ID，失败时直接返回 400。
func parseIDParam(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return id, true
}
