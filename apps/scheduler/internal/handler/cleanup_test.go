package handler

import (
	"testing"

	"github.com/kar1hsu/backplane/internal/task"
)

func TestOperationLogCleanup(t *testing.T) {
	job := OperationLogCleanup()
	if job.Name != "operation-log-cleanup" || job.Spec != "0 2 * * *" || job.Queue != "low" {
		t.Fatalf("cleanup schedule = %+v", job)
	}
	if job.Task.Type() != task.TypeCleanup || string(job.Task.Payload()) != "null" {
		t.Fatalf("cleanup task = %q, %q", job.Task.Type(), job.Task.Payload())
	}
}
