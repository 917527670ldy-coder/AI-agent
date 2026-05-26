package service

import (
	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
)

func toPBJob(job model.Job) *recruitpb.Job {
	return &recruitpb.Job{
		Id:           job.ID,
		HrId:         job.HRID,
		Title:        job.Title,
		Description:  job.Description,
		Requirements: job.Requirements,
		Location:     job.Location,
		Salary:       job.Salary,
		Status:       job.Status,
		CreatedAt:    formatTime(job.CreatedAt),
		UpdatedAt:    formatTime(job.UpdatedAt),
	}
}

func toPBJobs(jobs []model.Job) []*recruitpb.Job {
	result := make([]*recruitpb.Job, 0, len(jobs))
	for _, job := range jobs {
		result = append(result, toPBJob(job))
	}
	return result
}
