package main

import (
	"log"
	"net"

	"logic-grpc-service/internal/cache"
	"logic-grpc-service/internal/config"
	"logic-grpc-service/internal/db"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/service"
	"logic-grpc-service/internal/storage"

	"google.golang.org/grpc"
)

// main 启动核心业务 gRPC 服务：
// 1) 加载配置；
// 2) 连接 MySQL 与 OSS；
// 3) 注册各业务 Service 到 gRPC Server；
// 4) 对外监听并处理来自 web-gin-service 的调用。
func main() {
	// Logic 层负责真实业务处理（数据读写、规则校验、AI 逻辑）。
	cfg := config.Load()

	mysqlDB, err := db.ConnectMySQL(cfg.MySQLDSN)
	if err != nil {
		log.Fatalf("connect mysql failed: %v", err)
	}
	sqlDB, err := mysqlDB.DB()
	if err != nil {
		log.Fatalf("get mysql connection failed: %v", err)
	}
	defer sqlDB.Close()

	ossStorage, err := storage.NewOSSStorage(cfg.OSS)
	if err != nil {
		log.Printf("oss storage disabled: %v", err)
	}

	// 初始化 Redis 客户端（用于分布式锁、缓存等）
	redisClient, err := cache.NewRedisClient(cfg.Redis)
	if err != nil {
		log.Printf("redis connection disabled: %v", err)
		redisClient = nil // Redis 连接失败时降级运行
	} else {
		log.Printf("redis connected: %s", cfg.Redis.Addr)
	}

	listener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("listen grpc failed: %v", err)
	}

	grpcServer := grpc.NewServer()
	// 将 proto 中声明的服务接口，绑定到具体实现。
	recruitpb.RegisterAuthServiceServer(grpcServer, service.NewAuthService(mysqlDB))
	recruitpb.RegisterJobServiceServer(grpcServer, service.NewJobService(mysqlDB))
	recruitpb.RegisterCandidateServiceServer(grpcServer, service.NewCandidateService(mysqlDB, ossStorage, redisClient))
	recruitpb.RegisterInterviewServiceServer(grpcServer, service.NewInterviewService(mysqlDB))
	recruitpb.RegisterAIChatServiceServer(grpcServer, service.NewAIChatService(mysqlDB, cfg.AI, ossStorage))

	// 优雅退出：关闭 Redis 连接
	if redisClient != nil {
		defer func() {
			if err := redisClient.Close(); err != nil {
				log.Printf("redis close error: %v", err)
			}
		}()
	}

	log.Printf("logic-grpc-service listening on %s", cfg.GRPCAddr)
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("serve grpc failed: %v", err)
	}
}
