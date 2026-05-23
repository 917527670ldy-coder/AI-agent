package logicclient

import (
	"context"
	"time"

	"web-gin-service/internal/rpc/recruitpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type AuthClient struct {
	// conn 是 Web 到 Logic 的 gRPC 长连接，多个请求会复用它。
	conn *grpc.ClientConn

	// client 是 protoc 生成的 AuthService 客户端，真正发起远程调用。
	client recruitpb.AuthServiceClient
}

// NewAuthClient 建立到 Logic 认证服务的 gRPC 客户端连接。
func NewAuthClient(addr string) (*AuthClient, error) {
	// 本地开发阶段先用 insecure 明文连接；以后部署到公网时再升级为 TLS。
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &AuthClient{conn: conn, client: recruitpb.NewAuthServiceClient(conn)}, nil
}

// Close 关闭认证服务的 gRPC 连接。
func (c *AuthClient) Close() error {
	return c.conn.Close()
}

// Register 调用 Logic 的注册方法。
func (c *AuthClient) Register(ctx context.Context, req *recruitpb.RegisterRequest) (*recruitpb.RegisterResponse, error) {
	// 给每次 gRPC 调用设置超时，避免 Logic 异常时 Web 请求一直卡住。
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.Register(ctx, req)
}

// Login 调用 Logic 的登录方法。
func (c *AuthClient) Login(ctx context.Context, req *recruitpb.LoginRequest) (*recruitpb.LoginResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 这里看起来像本地函数调用，实际会通过网络进入 logic-grpc-service 的 Login 方法。
	return c.client.Login(ctx, req)
}
