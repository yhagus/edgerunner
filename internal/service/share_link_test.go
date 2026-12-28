package service

import (
	"context"
	"testing"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func TestSharedReportsFailClosedWithoutRollout(t *testing.T) {
	service := &TestRunService{}
	if _, err := service.PublishTestRunReport(context.Background(), &v1.PublishTestRunReportRequest{}); err != biz.Forbidden {
		t.Fatalf("publication error = %v", err)
	}
	if _, err := service.GetSharedTestRunReport(context.Background(), &v1.GetSharedTestRunReportRequest{Token: "anything"}); err != biz.NotFound {
		t.Fatalf("recipient error = %v", err)
	}
}
