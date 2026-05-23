package handler

import (
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"path/filepath"
	"strconv"
	"strings"

	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
)

type CandidateHandler struct {
	logic *logicclient.CandidateClient
}

// NewCandidateHandler 创建候选人相关 HTTP 处理器，负责资料、简历和投递接口。
func NewCandidateHandler(logic *logicclient.CandidateClient) *CandidateHandler {
	return &CandidateHandler{logic: logic}
}

type profileRequest struct {
	RealName          string `json:"real_name"`
	Phone             string `json:"phone"`
	Email             string `json:"email"`
	School            string `json:"school"`
	Education         string `json:"education"`
	Skills            string `json:"skills"`
	ProjectExperience string `json:"project_experience"`
}

type applyRequest struct {
	JobID int64 `json:"job_id" binding:"required"`
}

type statusRequest struct {
	Status string `json:"status" binding:"required"`
}

// GetProfile 查询当前候选人的结构化个人资料。
func (h *CandidateHandler) GetProfile(c *gin.Context) {
	resp, err := h.logic.GetProfile(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	if resp.Profile != nil && resp.Profile.Username == "" {
		resp.Profile.Username = c.GetString("username")
	}
	c.JSON(http.StatusOK, gin.H{"profile": resp.Profile})
}

// SaveProfile 保存当前候选人的个人资料，供投递和 HR 筛选使用。
func (h *CandidateHandler) SaveProfile(c *gin.Context) {
	var req profileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.SaveProfile(c.Request.Context(), &recruitpb.SaveProfileRequest{
		UserId:            c.GetInt64("user_id"),
		RealName:          req.RealName,
		Phone:             req.Phone,
		Email:             req.Email,
		School:            req.School,
		Education:         req.Education,
		Skills:            req.Skills,
		ProjectExperience: req.ProjectExperience,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// UploadResume 接收浏览器上传的简历文件，基础校验后通过 gRPC 交给 Logic 上传 OSS。
func (h *CandidateHandler) UploadResume(c *gin.Context) {
	fileHeader, err := c.FormFile("resume")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "resume file is required"})
		return
	}
	if fileHeader.Size > 10*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "resume file must be smaller than 10MB"})
		return
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if _, ok := allowedResumeTypes()[ext]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only pdf, doc and docx files are allowed"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "open resume failed"})
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "read resume failed"})
		return
	}

	resp, err := h.logic.UploadResume(c.Request.Context(), &recruitpb.UploadResumeRequest{
		UserId:   c.GetInt64("user_id"),
		FileName: fileHeader.Filename,
		FileType: ext,
		FileSize: fileHeader.Size,
		Content:  content,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message, "resume_id": resp.Resume.Id, "file_name": resp.Resume.FileName})
}

// GetLatestResume 查询当前候选人最新上传的简历元信息。
func (h *CandidateHandler) GetLatestResume(c *gin.Context) {
	resp, err := h.logic.GetLatestResume(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	if !resp.Exists {
		c.JSON(http.StatusOK, gin.H{"exists": false, "resume": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"exists": true, "resume": resp.Resume})
}

// PreviewLatestResume 为当前候选人的最新简历生成临时预览链接。
func (h *CandidateHandler) PreviewLatestResume(c *gin.Context) {
	resp, err := h.logic.GetLatestResumeURL(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	fileType := strings.ToLower(filepath.Ext(resp.FileName))
	c.JSON(http.StatusOK, gin.H{
		"preview_url": resp.DownloadUrl,
		"file_name":   resp.FileName,
		"file_type":   fileType,
		"expires_in":  resp.ExpiresIn,
	})
}

// PreviewLatestResumeFile 通过 Web 服务代理 OSS 文件流，确保浏览器可稳定内嵌预览 PDF。
func (h *CandidateHandler) PreviewLatestResumeFile(c *gin.Context) {
	resp, err := h.logic.GetLatestResumeURL(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	h.proxySignedResume(c, resp.DownloadUrl, resp.FileName)
}

// ApplyJob 接收候选人投递岗位请求，并交给 Logic 做完整业务校验。
func (h *CandidateHandler) ApplyJob(c *gin.Context) {
	var req applyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.ApplyJob(c.Request.Context(), &recruitpb.ApplyJobRequest{
		CandidateId: c.GetInt64("user_id"),
		JobId:       req.JobID,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// ListMyApplications 查询当前候选人的全部投递记录。
func (h *CandidateHandler) ListMyApplications(c *gin.Context) {
	resp, err := h.logic.ListMyApplications(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"applications": resp.Applications})
}

// ListHRApplications 查询 HR 名下岗位收到的投递，并支持关键词、状态、学历筛选。
func (h *CandidateHandler) ListHRApplications(c *gin.Context) {
	jobID, _ := strconv.ParseInt(strings.TrimSpace(c.Query("job_id")), 10, 64)
	resp, err := h.logic.ListHRApplications(c.Request.Context(), &recruitpb.HRApplicationFilterRequest{
		HrId:      c.GetInt64("user_id"),
		Keyword:   c.Query("keyword"),
		Status:    c.Query("status"),
		Education: c.Query("education"),
		JobId:     jobID,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"applications": resp.Applications})
}

// UpdateApplicationStatus 让 HR 推进投递状态，例如已查看、进入面试或不合适。
func (h *CandidateHandler) UpdateApplicationStatus(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	var req statusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.UpdateApplicationStatus(c.Request.Context(), &recruitpb.UpdateApplicationStatusRequest{
		HrId:          c.GetInt64("user_id"),
		ApplicationId: id,
		Status:        req.Status,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message})
}

// DownloadApplicationResume 为 HR 生成某条投递对应简历的临时下载链接。
func (h *CandidateHandler) DownloadApplicationResume(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	resp, err := h.logic.GetApplicationResumeURL(c.Request.Context(), &recruitpb.OwnerResourceRequest{
		OwnerId: c.GetInt64("user_id"),
		Id:      id,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"download_url": resp.DownloadUrl, "file_name": resp.FileName, "expires_in": resp.ExpiresIn})
}

// PreviewApplicationResumeFile 通过 Web 服务代理 HR 侧简历预览流，避免 OSS 链接被浏览器直接下载导致预览空白。
func (h *CandidateHandler) PreviewApplicationResumeFile(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	resp, err := h.logic.GetApplicationResumeURL(c.Request.Context(), &recruitpb.OwnerResourceRequest{
		OwnerId: c.GetInt64("user_id"),
		Id:      id,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	h.proxySignedResume(c, resp.DownloadUrl, resp.FileName)
}

// allowedResumeTypes 定义 Web 层允许接收的简历文件类型。
func allowedResumeTypes() map[string]string {
	return map[string]string{
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
}

// proxySignedResume 从 Logic 返回的签名 URL 拉取文件并原样回传给前端，统一预览行为。
func (h *CandidateHandler) proxySignedResume(c *gin.Context, signedURL, fileName string) {
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, signedURL, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "build preview request failed"})
		return
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "fetch preview file failed"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("fetch preview file failed: upstream status %d", resp.StatusCode)})
		return
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	if fileName != "" {
		c.Header("Content-Disposition", fmt.Sprintf("inline; filename*=UTF-8''%s", neturl.PathEscape(fileName)))
	} else {
		c.Header("Content-Disposition", "inline")
	}
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, resp.Body); err != nil {
		c.Error(err)
	}
}
