package handler

import (
	"net/http"
	"time"

	"web-gin-service/internal/cache"
	"web-gin-service/internal/middleware"
	"web-gin-service/internal/rpc/logicclient"
	"web-gin-service/internal/rpc/recruitpb"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/status"
)

type AuthHandler struct {
	// Web 层不直接操作注册/登录数据库逻辑，而是通过 authClient 调 Logic gRPC 服务。
	authClient *logicclient.AuthClient

	// JWT 仍然由 Web 层签发，因为 JWT 是浏览器访问 HTTP API 的凭证。
	jwtSecret string

	// Redis 用于 JWT 黑名单（登出后 Token 立即失效）。
	redis *cache.RedisClient
}

// NewAuthHandler 创建认证 HTTP 处理器，负责登录注册接口和 JWT 签发。
func NewAuthHandler(authClient *logicclient.AuthClient, jwtSecret string, redis *cache.RedisClient) *AuthHandler {
	return &AuthHandler{authClient: authClient, jwtSecret: jwtSecret, redis: redis}
}

type registerRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=6,max=64"`
	Role     string `json:"role" binding:"required"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type authUser struct {
	ID       int64
	Username string
	Role     string
}

// Register 接收前端注册请求，转发给 Logic gRPC 服务创建账号。
func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	// 这里绑定的是前端发来的 HTTP JSON 请求。
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Web 把 HTTP 请求转换成 gRPC 请求，交给 Logic 服务完成真正注册逻辑。
	resp, err := h.authClient.Register(c.Request.Context(), &recruitpb.RegisterRequest{
		Username: req.Username,
		Password: req.Password,
		Role:     req.Role,
	})
	if err != nil {
		// gRPC 错误码不能直接返回给浏览器，需要转换成 HTTP 状态码和错误文案。
		c.JSON(grpcHTTPStatus(err), gin.H{"error": grpcMessage(err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": resp.Message, "user_id": resp.UserId})
}

// Login 接收前端登录请求，调用 Logic 校验账号密码，成功后返回 JWT。
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	// 前端传 username/password 到 Web，Web 只做 HTTP 参数绑定。
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 真正的账号查询和密码校验在 Logic 服务里完成。
	resp, err := h.authClient.Login(c.Request.Context(), &recruitpb.LoginRequest{
		Username: req.Username,
		Password: req.Password,
	})
	if err != nil {
		c.JSON(grpcHTTPStatus(err), gin.H{"error": grpcMessage(err)})
		return
	}

	// Logic 只返回用户身份信息；Web 拿这些信息给浏览器签发 JWT。
	user := &authUser{ID: resp.UserId, Username: resp.Username, Role: resp.Role}
	token, err := h.generateToken(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generate token failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		},
	})
}

// Profile 返回 JWT 中解析出的当前登录用户身份信息。
func (h *AuthHandler) Profile(c *gin.Context) {
	// Profile 不需要访问 Logic，因为 JWT 中间件已经把用户身份解析到 Gin 上下文里。
	c.JSON(http.StatusOK, gin.H{
		"id":       c.GetInt64("user_id"),
		"username": c.GetString("username"),
		"role":     c.GetString("role"),
	})
}

// Logout 将当前 JWT 加入黑名单，使其立即失效。
// 用户登出后，即使 Token 未过期也无法继续使用。
func (h *AuthHandler) Logout(c *gin.Context) {
	tokenString, exists := c.Get("token_string")
	if !exists || tokenString == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token not found in context"})
		return
	}

	token := tokenString.(string)

	// 获取 Token 的剩余有效期，黑名单 Key 的过期时间应与之相同
	// 这样 Token 过期后黑名单 Key 自动删除，避免 Redis 内存浪费
	claims := &middleware.Claims{}
	parsedToken, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		return []byte(h.jwtSecret), nil
	})
	if err != nil || !parsedToken.Valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid token"})
		return
	}

	// 计算剩余有效期
	var ttl time.Duration
	if claims.ExpiresAt != nil {
		remaining := time.Until(claims.ExpiresAt.Time)
		if remaining > 0 {
			ttl = remaining
		} else {
			// Token 已过期，没必要加入黑名单
			c.JSON(http.StatusOK, gin.H{"message": "logout success (token already expired)"})
			return
		}
	} else {
		// 没有设置过期时间的 Token，设置一个默认的黑名单过期时间（24 小时）
		ttl = 24 * time.Hour
	}

	// 将 Token 加入 Redis 黑名单
	blacklistKey := "jwt:blacklist:" + token
	if h.redis != nil {
		err := h.redis.Set(c.Request.Context(), blacklistKey, "revoked", ttl)
		if err != nil {
			// Redis 错误时记录日志但仍返回成功（降级策略）
			// 生产环境可根据需求决定是否返回错误
			c.JSON(http.StatusOK, gin.H{"message": "logout success (cache error, token will still expire naturally)"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "logout success"})
}

// generateToken 根据用户 ID、用户名和角色生成浏览器后续访问接口用的 JWT。
func (h *AuthHandler) generateToken(user *authUser) (string, error) {
	// Claims 是 JWT 里的用户身份数据。后续 HR/候选人接口会根据 role 做权限控制。
	claims := middleware.Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(h.jwtSecret))
}

// grpcMessage 从 gRPC 错误中提取适合返回给前端的错误文案。
func grpcMessage(err error) string {
	// 从 gRPC error 中取出 Logic 服务返回的错误消息。
	if st, ok := status.FromError(err); ok {
		return st.Message()
	}
	return err.Error()
}

// grpcHTTPStatus 把 gRPC 错误码转换成对应的 HTTP 状态码。
func grpcHTTPStatus(err error) int {
	// 把 gRPC 的错误码转换成浏览器更熟悉的 HTTP 状态码。
	if st, ok := status.FromError(err); ok {
		switch st.Code().String() {
		case "InvalidArgument":
			return http.StatusBadRequest
		case "AlreadyExists":
			return http.StatusBadRequest
		case "Unauthenticated":
			return http.StatusUnauthorized
		default:
			return http.StatusInternalServerError
		}
	}
	return http.StatusInternalServerError
}
