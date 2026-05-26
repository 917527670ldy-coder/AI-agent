package handler

import (
	"net/http"

	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
)

// AIChatHandler 负责 AI 对话相关 HTTP 接口。
type AIChatHandler struct {
	logic *logicclient.AIChatClient
}

// NewAIChatHandler 创建 AI 对话处理器。
func NewAIChatHandler(logic *logicclient.AIChatClient) *AIChatHandler {
	return &AIChatHandler{logic: logic}
}

type aiChatRequest struct {
	Question string `json:"question" binding:"required"`
}

// Chat 接收 HR 的自然语言问题，并通过 logic-grpc-service 返回 AI 回答。
func (h *AIChatHandler) Chat(c *gin.Context) {
	var req aiChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.logic.Chat(c.Request.Context(), &recruitpb.AIChatRequest{
		HrId:     c.GetInt64("user_id"),
		Question: req.Question,
	})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"answer": resp.Answer})
}

// History 查询当前 HR 的 AI 对话历史。
func (h *AIChatHandler) History(c *gin.Context) {
	resp, err := h.logic.ListHistory(c.Request.Context(), &recruitpb.UserIDRequest{UserId: c.GetInt64("user_id")})
	if err != nil {
		respondGRPCError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": resp.Messages})
}
