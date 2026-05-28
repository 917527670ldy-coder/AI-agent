package service

import (
	"logic-grpc-service/internal/cache"
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/storage"

	"gorm.io/gorm"
)

type CandidateService struct {
	recruitpb.UnimplementedCandidateServiceServer
	db      *gorm.DB
	storage *storage.OSSStorage
	redis   *cache.RedisClient
}

func NewCandidateService(db *gorm.DB, ossStorage *storage.OSSStorage, redis *cache.RedisClient) *CandidateService {
	return &CandidateService{db: db, storage: ossStorage, redis: redis}
}
