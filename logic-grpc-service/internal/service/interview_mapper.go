package service

import (
	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"
)

func toPBInterview(interview model.Interview) *recruitpb.Interview {
	return &recruitpb.Interview{
		Id:             interview.ID,
		ApplicationId:  interview.ApplicationID,
		JobId:          interview.JobID,
		HrId:           interview.HRID,
		CandidateId:    interview.CandidateID,
		InterviewTime:  formatTime(interview.InterviewTime),
		Mode:           interview.Mode,
		Location:       interview.Location,
		Note:           interview.Note,
		Status:         interview.Status,
		JobTitle:       interview.JobTitle,
		CandidateName:  interview.CandidateName,
		CandidatePhone: interview.CandidatePhone,
		CandidateEmail: interview.CandidateEmail,
	}
}

func toPBInterviews(interviews []model.Interview) []*recruitpb.Interview {
	result := make([]*recruitpb.Interview, 0, len(interviews))
	for _, interview := range interviews {
		result = append(result, toPBInterview(interview))
	}
	return result
}
