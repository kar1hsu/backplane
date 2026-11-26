package handler

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

func Email(log *zap.SugaredLogger) asynq.HandlerFunc {
	return func(_ context.Context, job *asynq.Task) error {
		var p task.EmailPayload
		if err := json.Unmarshal(job.Payload(), &p); err != nil {
			return fmt.Errorf("unmarshal email payload: %w", err)
		}

		// TODO: replace with real email sending logic
		log.Infof("[task] sending email to=%s subject=%s", p.To, p.Subject)
		return nil
	}
}
