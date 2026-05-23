package logicclient

import (
	"context"
	"time"

	"web-gin-service/internal/rpc/recruitpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type JobClient struct {
	conn   *grpc.ClientConn
	client recruitpb.JobServiceClient
}

// NewJobClient 建立到 Logic 岗位服务的 gRPC 客户端连接。
func NewJobClient(addr string) (*JobClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &JobClient{conn: conn, client: recruitpb.NewJobServiceClient(conn)}, nil
}

// Close 关闭岗位服务的 gRPC 连接。
func (c *JobClient) Close() error {
	return c.conn.Close()
}

// CreateJob 远程调用 Logic 创建岗位。
func (c *JobClient) CreateJob(ctx context.Context, req *recruitpb.CreateJobRequest) (*recruitpb.JobResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.CreateJob(ctx, req)
}

// ListMyJobs 远程调用 Logic 查询 HR 自己的岗位。
func (c *JobClient) ListMyJobs(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.JobListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListMyJobs(ctx, req)
}

// ListPublicJobs 远程调用 Logic 查询公开岗位。
func (c *JobClient) ListPublicJobs(ctx context.Context) (*recruitpb.JobListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListPublicJobs(ctx, &recruitpb.Empty{})
}

// GetPublicJob 远程调用 Logic 查询公开岗位详情。
func (c *JobClient) GetPublicJob(ctx context.Context, req *recruitpb.IDRequest) (*recruitpb.JobResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetPublicJob(ctx, req)
}

// UpdateJob 远程调用 Logic 更新岗位。
func (c *JobClient) UpdateJob(ctx context.Context, req *recruitpb.UpdateJobRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.UpdateJob(ctx, req)
}

// CloseJob 远程调用 Logic 下架岗位。
func (c *JobClient) CloseJob(ctx context.Context, req *recruitpb.OwnerResourceRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.CloseJob(ctx, req)
}
