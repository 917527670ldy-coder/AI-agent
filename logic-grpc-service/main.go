package main

import (
	"log"
	"net"

	"logic-grpc-service/internal/config"
	"logic-grpc-service/internal/db"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/service"
	"logic-grpc-service/internal/storage"

	"google.golang.org/grpc"
)

// main 启动 Logic gRPC 服务，并注册认证、岗位、候选人、面试和 AI 服务实现。
func main() {
	// Logic 服务负责真正的业务处理，所以它需要连接 MySQL 和 OSS。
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

	listener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("listen grpc failed: %v", err)
	}

	grpcServer := grpc.NewServer()
	// proto 里声明了几个 service，这里就把几个具体实现注册进去。
	recruitpb.RegisterAuthServiceServer(grpcServer, service.NewAuthService(mysqlDB))
	recruitpb.RegisterJobServiceServer(grpcServer, service.NewJobService(mysqlDB))
	recruitpb.RegisterCandidateServiceServer(grpcServer, service.NewCandidateService(mysqlDB, ossStorage))
	recruitpb.RegisterInterviewServiceServer(grpcServer, service.NewInterviewService(mysqlDB))
	recruitpb.RegisterAIChatServiceServer(grpcServer, service.NewAIChatService(mysqlDB, cfg.AI, ossStorage))

	log.Printf("logic-grpc-service listening on %s", cfg.GRPCAddr)
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("serve grpc failed: %v", err)
	}
}
