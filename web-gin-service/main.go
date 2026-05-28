package main

import (
	"log"

	"web-gin-service/internal/cache"
	"web-gin-service/internal/config"
	"web-gin-service/internal/handler"
	"web-gin-service/internal/middleware"
	"web-gin-service/internal/rpc/logicclient"

	"github.com/gin-gonic/gin"
)

// main 启动 Gin 网关服务：
// 1) 提供前端页面入口；
// 2) 注册 HTTP API 路由；
// 3) 完成 JWT 鉴权与角色校验；
// 4) 把业务请求转发给 logic-grpc-service。
func main() {
	// Web 层只做"接入与转发"：接收浏览器请求、鉴权、参数转换、调用 gRPC。
	cfg := config.Load()

	// 初始化 Redis 客户端（用于 JWT 黑名单、缓存、限流等）
	redisClient, err := cache.NewRedisClient(cfg.Redis)
	if err != nil {
		log.Printf("redis connection disabled: %v", err)
		redisClient = nil // Redis 连接失败时降级运行（无黑名单功能）
	} else {
		log.Printf("redis connected: %s", cfg.Redis.Addr)
	}

	authClient, err := logicclient.NewAuthClient(cfg.LogicGRPCAddr)
	if err != nil {
		log.Fatalf("connect logic auth grpc failed: %v", err)
	}
	defer authClient.Close()

	jobClient, err := logicclient.NewJobClient(cfg.LogicGRPCAddr)
	if err != nil {
		log.Fatalf("connect logic job grpc failed: %v", err)
	}
	defer jobClient.Close()

	candidateClient, err := logicclient.NewCandidateClient(cfg.LogicGRPCAddr)
	if err != nil {
		log.Fatalf("connect logic candidate grpc failed: %v", err)
	}
	defer candidateClient.Close()

	interviewClient, err := logicclient.NewInterviewClient(cfg.LogicGRPCAddr)
	if err != nil {
		log.Fatalf("connect logic interview grpc failed: %v", err)
	}
	defer interviewClient.Close()

	aiChatClient, err := logicclient.NewAIChatClient(cfg.LogicGRPCAddr)
	if err != nil {
		log.Fatalf("connect logic ai chat grpc failed: %v", err)
	}
	defer aiChatClient.Close()

	authHandler := handler.NewAuthHandler(authClient, cfg.JWTSecret, redisClient)
	jobHandler := handler.NewJobHandler(jobClient)
	candidateHandler := handler.NewCandidateHandler(candidateClient)
	interviewHandler := handler.NewInterviewHandler(interviewClient)
	aiChatHandler := handler.NewAIChatHandler(aiChatClient)
	dashboardHandler := handler.NewDashboardHandler(jobClient, candidateClient, interviewClient)

	r := gin.Default()
	r.Use(middleware.CORS())

	// 前端页面入口（静态文件）。
	r.GET("/", func(c *gin.Context) {
		c.Redirect(302, "/login")
	})
	r.StaticFile("/login", "../login-frontend/index.html")
	r.StaticFile("/hr", "../hr-frontend/index.html")
	r.StaticFile("/user", "../user-frontend/index.html")

	api := r.Group("/api")
	{
		// 认证相关接口：注册、登录、登出、获取当前用户信息。
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.GET("/profile", middleware.JWTAuth(cfg.JWTSecret, redisClient), authHandler.Profile)
			auth.POST("/logout", middleware.JWTAuth(cfg.JWTSecret, redisClient), authHandler.Logout)
		}

		// 候选人可匿名查看的岗位接口。
		api.GET("/jobs", jobHandler.ListPublicJobs)
		api.GET("/jobs/:id", jobHandler.GetPublicJob)

		// HR 专属接口：必须登录且角色为 hr。
		hr := api.Group("/hr", middleware.JWTAuth(cfg.JWTSecret, redisClient), middleware.RequireRole("hr"))
		{
			hr.GET("/summary", dashboardHandler.HRSummary)
			hr.POST("/jobs", jobHandler.Create)
			hr.GET("/jobs", jobHandler.ListMyJobs)
			hr.PUT("/jobs/:id", jobHandler.Update)
			hr.DELETE("/jobs/:id", jobHandler.Close)
			hr.GET("/applications", candidateHandler.ListHRApplications)
			hr.PUT("/applications/:id/status", candidateHandler.UpdateApplicationStatus)
			hr.GET("/applications/:id/resume-url", candidateHandler.DownloadApplicationResume)
			hr.GET("/applications/:id/resume-preview", candidateHandler.PreviewApplicationResumeFile)
			hr.POST("/interviews", interviewHandler.Create)
			hr.GET("/interviews", interviewHandler.ListHRInterviews)
			hr.PUT("/interviews/:id/status", interviewHandler.UpdateStatus)
			hr.POST("/ai/chat", aiChatHandler.Chat)
			hr.GET("/ai/history", aiChatHandler.History)
		}

		// 候选人专属接口：必须登录且角色为 candidate。
		candidate := api.Group("/candidate", middleware.JWTAuth(cfg.JWTSecret, redisClient), middleware.RequireRole("candidate"))
		{
			candidate.GET("/summary", dashboardHandler.CandidateSummary)
			candidate.GET("/profile", candidateHandler.GetProfile)
			candidate.PUT("/profile", candidateHandler.SaveProfile)
			candidate.POST("/resume", candidateHandler.UploadResume)
			candidate.GET("/resume", candidateHandler.GetLatestResume)
			candidate.GET("/resume/preview", candidateHandler.PreviewLatestResume)
			candidate.GET("/resume/preview/file", candidateHandler.PreviewLatestResumeFile)
			candidate.POST("/applications", candidateHandler.ApplyJob)
			candidate.GET("/applications", candidateHandler.ListMyApplications)
			candidate.GET("/interviews", interviewHandler.ListCandidateInterviews)
			candidate.PUT("/interviews/:id/status", interviewHandler.CandidateUpdateStatus)
		}
	}

	// 关闭 Redis 连接（优雅退出）
	if redisClient != nil {
		defer func() {
			if err := redisClient.Close(); err != nil {
				log.Printf("redis close error: %v", err)
			}
		}()
	}

	log.Printf("web-gin-service listening on %s", cfg.ServerAddr)
	if err := r.Run(cfg.ServerAddr); err != nil {
		log.Fatalf("server run failed: %v", err)
	}
}
