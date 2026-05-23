package main

import (
	"log"

	"web-gin-service/internal/config"
	"web-gin-service/internal/handler"
	"web-gin-service/internal/middleware"
	"web-gin-service/internal/rpc/logicclient"

	"github.com/gin-gonic/gin"
)

// main 启动 Gin Web 网关，注册 HTTP 路由，并把请求转发到 Logic gRPC 服务。
func main() {
	// Web 服务现在只做 HTTP 入口：接收浏览器请求、校验 JWT、再调用 Logic gRPC 服务。
	cfg := config.Load()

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

	authHandler := handler.NewAuthHandler(authClient, cfg.JWTSecret)
	jobHandler := handler.NewJobHandler(jobClient)
	candidateHandler := handler.NewCandidateHandler(candidateClient)
	interviewHandler := handler.NewInterviewHandler(interviewClient)
	aiChatHandler := handler.NewAIChatHandler(aiChatClient)

	r := gin.Default()
	r.Use(middleware.CORS())

	r.GET("/", func(c *gin.Context) {
		c.Redirect(302, "/login")
	})
	r.StaticFile("/login", "../login-frontend/index.html")
	r.StaticFile("/hr", "../hr-frontend/index.html")
	r.StaticFile("/user", "../user-frontend/index.html")

	api := r.Group("/api")
	{
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.GET("/profile", middleware.JWTAuth(cfg.JWTSecret), authHandler.Profile)
		}

		api.GET("/jobs", jobHandler.ListPublicJobs)
		api.GET("/jobs/:id", jobHandler.GetPublicJob)

		hr := api.Group("/hr", middleware.JWTAuth(cfg.JWTSecret), middleware.RequireRole("hr"))
		{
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

		candidate := api.Group("/candidate", middleware.JWTAuth(cfg.JWTSecret), middleware.RequireRole("candidate"))
		{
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

	log.Printf("web-gin-service listening on %s", cfg.ServerAddr)
	if err := r.Run(cfg.ServerAddr); err != nil {
		log.Fatalf("server run failed: %v", err)
	}
}
