package middleware

import (
	"net/http"
	"strings"

	"web-gin-service/internal/cache"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Claims 是 JWT 里保存的业务身份信息。
type Claims struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// JWTAuth 校验 Authorization Bearer Token，并把用户信息写入 Gin Context。
// 支持可选的 Redis 黑名单校验：如果传入了 redisClient，则会检查 Token 是否已被吊销。
func JWTAuth(secret string, redisClient *cache.RedisClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing authorization header"})
			c.Abort()
			return
		}

		parts := strings.Fields(authHeader)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
			c.Abort()
			return
		}

		tokenString := parts[1]

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		// 检查 Token 是否在黑名单中（用户已登出或 Token 被吊销）
		if redisClient != nil {
			blacklistKey := "jwt:blacklist:" + tokenString
			exists, err := redisClient.Exists(c.Request.Context(), blacklistKey)
			if err != nil {
				// Redis 错误时记录日志但不阻断请求（降级策略）
				// 生产环境可根据需求决定是否阻断
			} else if exists > 0 {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "token has been revoked"})
				c.Abort()
				return
			}
		}

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Set("token_string", tokenString) // 保存原始 token，用于登出时加入黑名单
		c.Next()
	}
}

// RequireRole 校验当前登录用户角色，防止越权访问。
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != role {
			c.JSON(http.StatusForbidden, gin.H{"error": "permission denied"})
			c.Abort()
			return
		}

		c.Next()
	}
}
