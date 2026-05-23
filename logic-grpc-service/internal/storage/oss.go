package storage

import (
	"bytes"
	"fmt"
	"io"
	"time"

	"logic-grpc-service/internal/config"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

type OSSStorage struct {
	bucket *oss.Bucket
}

// NewOSSStorage 根据环境变量中的 OSS 配置创建 Bucket 客户端。
func NewOSSStorage(cfg config.OSSConfig) (*OSSStorage, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" {
		return nil, fmt.Errorf("oss config is incomplete")
	}
	client, err := oss.New(cfg.Endpoint, cfg.AccessKeyID, cfg.AccessKeySecret)
	if err != nil {
		return nil, err
	}
	bucket, err := client.Bucket(cfg.Bucket)
	if err != nil {
		return nil, err
	}
	return &OSSStorage{bucket: bucket}, nil
}

// PutBytes 把内存中的文件内容上传到私有 OSS Bucket。
func (s *OSSStorage) PutBytes(objectKey string, data []byte, contentType string) error {
	return s.bucket.PutObject(
		objectKey,
		bytes.NewReader(data),
		oss.ContentType(contentType),
		// 直接把对象元信息写成 inline，避免浏览器总是按附件下载。
		oss.ContentDisposition("inline"),
	)
}

// SignedGetURL 为私有 OSS 文件生成带过期时间的临时访问链接。
func (s *OSSStorage) SignedGetURL(objectKey string, expires time.Duration) (string, error) {
	seconds := int64(expires.Seconds())
	if seconds <= 0 {
		seconds = 300
	}

	// 不再覆盖 response header，避免部分 OSS 场景下返回 InvalidRequest。
	return s.bucket.SignURL(objectKey, oss.HTTPGet, seconds)
}

// GetBytes 从 OSS 读取对象内容到内存，供后续做文本解析或二次处理。
func (s *OSSStorage) GetBytes(objectKey string) ([]byte, error) {
	reader, err := s.bucket.GetObject(objectKey)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}
