package logicclient

import (
	"context"
	"time"

	"web-gin-service/internal/rpc/recruitpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type InterviewClient struct {
	conn   *grpc.ClientConn
	client recruitpb.InterviewServiceClient
}

// NewInterviewClient 建立到 Logic 面试服务的 gRPC 客户端连接。
func NewInterviewClient(addr string) (*InterviewClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &InterviewClient{conn: conn, client: recruitpb.NewInterviewServiceClient(conn)}, nil
}

// Close 关闭面试服务的 gRPC 连接。
func (c *InterviewClient) Close() error {
	return c.conn.Close()
}

// CreateInterview 远程调用 Logic 创建面试安排。
func (c *InterviewClient) CreateInterview(ctx context.Context, req *recruitpb.CreateInterviewRequest) (*recruitpb.IDResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.CreateInterview(ctx, req)
}

// ListHRInterviews 远程调用 Logic 查询 HR 面试列表。
func (c *InterviewClient) ListHRInterviews(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.InterviewListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListHRInterviews(ctx, req)
}

// ListCandidateInterviews 远程调用 Logic 查询候选人面试邀请。
func (c *InterviewClient) ListCandidateInterviews(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.InterviewListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListCandidateInterviews(ctx, req)
}

// UpdateInterviewStatus 远程调用 Logic 更新面试状态。
func (c *InterviewClient) UpdateInterviewStatus(ctx context.Context, req *recruitpb.UpdateInterviewStatusRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.UpdateInterviewStatus(ctx, req)
}
