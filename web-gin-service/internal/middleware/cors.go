package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CORS 处理浏览器跨域请求，让独立前端页面可以调用本地后端 API。
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 开发阶段允许前端页面跨域访问后端接口，后续上线时需要改成指定域名。
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
