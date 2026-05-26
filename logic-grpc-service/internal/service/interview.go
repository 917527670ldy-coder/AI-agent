package service

import (
	"logic-grpc-service/internal/rpc/recruitpb"

	"gorm.io/gorm"
)

type InterviewService struct {
	recruitpb.UnimplementedInterviewServiceServer
	db *gorm.DB
}

func NewInterviewService(db *gorm.DB) *InterviewService {
	return &InterviewService{db: db}
}
