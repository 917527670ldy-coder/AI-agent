package logicclient

import (
	"context"
	"time"

	"web-gin-service/internal/rpc/recruitpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type AIChatClient struct {
	conn   *grpc.ClientConn
	client recruitpb.AIChatServiceClient
}

// NewAIChatClient 建立到 Logic AI 对话服务的 gRPC 客户端连接。
func NewAIChatClient(addr string) (*AIChatClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &AIChatClient{conn: conn, client: recruitpb.NewAIChatServiceClient(conn)}, nil
}

// Close 关闭 AI 对话服务的 gRPC 连接。
func (c *AIChatClient) Close() error {
	return c.conn.Close()
}

// Chat 远程调用 Logic/Eino 生成招聘问答结果。
func (c *AIChatClient) Chat(ctx context.Context, req *recruitpb.AIChatRequest) (*recruitpb.AIChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.Chat(ctx, req)
}

// ListHistory 远程调用 Logic 查询 AI 对话历史。
func (c *AIChatClient) ListHistory(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.AIChatHistoryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListHistory(ctx, req)
}
