package service

import (
	"logic-grpc-service/internal/rpc/recruitpb"
	"logic-grpc-service/internal/storage"

	"gorm.io/gorm"
)

type CandidateService struct {
	recruitpb.UnimplementedCandidateServiceServer
	db      *gorm.DB
	storage *storage.OSSStorage
}

func NewCandidateService(db *gorm.DB, ossStorage *storage.OSSStorage) *CandidateService {
	return &CandidateService{db: db, storage: ossStorage}
}
