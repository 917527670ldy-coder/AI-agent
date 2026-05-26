package service

import (
	"logic-grpc-service/internal/rpc/recruitpb"

	"gorm.io/gorm"
)

type JobService struct {
	recruitpb.UnimplementedJobServiceServer
	db *gorm.DB
}

func NewJobService(db *gorm.DB) *JobService {
	return &JobService{db: db}
}
