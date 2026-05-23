package logicclient

import (
	"context"
	"time"

	"web-gin-service/internal/rpc/recruitpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type CandidateClient struct {
	conn   *grpc.ClientConn
	client recruitpb.CandidateServiceClient
}

// NewCandidateClient 建立到 Logic 候选人服务的 gRPC 客户端连接。
func NewCandidateClient(addr string) (*CandidateClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &CandidateClient{conn: conn, client: recruitpb.NewCandidateServiceClient(conn)}, nil
}

// Close 关闭候选人服务的 gRPC 连接。
func (c *CandidateClient) Close() error {
	return c.conn.Close()
}

// GetProfile 远程调用 Logic 查询候选人资料。
func (c *CandidateClient) GetProfile(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetProfile(ctx, req)
}

// SaveProfile 远程调用 Logic 保存候选人资料。
func (c *CandidateClient) SaveProfile(ctx context.Context, req *recruitpb.SaveProfileRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.SaveProfile(ctx, req)
}

// UploadResume 远程调用 Logic 上传简历到私有 OSS。
func (c *CandidateClient) UploadResume(ctx context.Context, req *recruitpb.UploadResumeRequest) (*recruitpb.ResumeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return c.client.UploadResume(ctx, req)
}

// GetLatestResume 远程调用 Logic 查询最新简历。
func (c *CandidateClient) GetLatestResume(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ResumeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetLatestResume(ctx, req)
}

// GetLatestResumeURL 远程调用 Logic 为候选人最新简历生成临时签名 URL。
func (c *CandidateClient) GetLatestResumeURL(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ResumeURLResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetLatestResumeURL(ctx, req)
}

// ApplyJob 远程调用 Logic 创建投递记录。
func (c *CandidateClient) ApplyJob(ctx context.Context, req *recruitpb.ApplyJobRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ApplyJob(ctx, req)
}

// ListMyApplications 远程调用 Logic 查询候选人自己的投递记录。
func (c *CandidateClient) ListMyApplications(ctx context.Context, req *recruitpb.UserIDRequest) (*recruitpb.ApplicationListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListMyApplications(ctx, req)
}

// ListHRApplications 远程调用 Logic 查询 HR 的投递看板数据。
func (c *CandidateClient) ListHRApplications(ctx context.Context, req *recruitpb.HRApplicationFilterRequest) (*recruitpb.ApplicationListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.ListHRApplications(ctx, req)
}

// UpdateApplicationStatus 远程调用 Logic 更新投递状态。
func (c *CandidateClient) UpdateApplicationStatus(ctx context.Context, req *recruitpb.UpdateApplicationStatusRequest) (*recruitpb.MessageResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.UpdateApplicationStatus(ctx, req)
}

// GetApplicationResumeURL 远程调用 Logic 获取简历临时签名 URL。
func (c *CandidateClient) GetApplicationResumeURL(ctx context.Context, req *recruitpb.OwnerResourceRequest) (*recruitpb.ResumeURLResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetApplicationResumeURL(ctx, req)
}
