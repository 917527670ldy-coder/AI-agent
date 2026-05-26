package handler

import (
	"testing"

	"web-gin-service/internal/rpc/recruitpb"
)

func TestCountApplicationByStatus(t *testing.T) {
	apps := []*recruitpb.Application{
		{Status: "submitted"},
		{Status: "viewed"},
		{Status: "interview"},
		{Status: "interview"},
	}
	if got := countApplicationByStatus(apps, "interview"); got != 2 {
		t.Fatalf("countApplicationByStatus() = %d, want 2", got)
	}
}

func TestCountInterviewByStatus(t *testing.T) {
	items := []*recruitpb.Interview{
		{Status: "scheduled"},
		{Status: "accepted"},
		{Status: "done"},
	}
	if got := countInterviewByStatus(items, "scheduled", "accepted"); got != 2 {
		t.Fatalf("countInterviewByStatus() = %d, want 2", got)
	}
}

func TestProfileCompleteness(t *testing.T) {
	profile := &recruitpb.CandidateProfile{
		RealName:          "Tom",
		Phone:             "123",
		Email:             "tom@example.com",
		School:            "ABC",
		Education:         "Bachelor",
		Skills:            "Go",
		ProjectExperience: "Built X",
	}
	if got := profileCompleteness(profile, true); got != 100 {
		t.Fatalf("profileCompleteness() = %d, want 100", got)
	}

	partial := &recruitpb.CandidateProfile{
		RealName: "Tom",
	}
	if got := profileCompleteness(partial, false); got != 12 {
		t.Fatalf("profileCompleteness(partial) = %d, want 12", got)
	}
}
