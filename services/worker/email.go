package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

func emailHandler(log *zap.SugaredLogger) HandlerFunc {
	return func(_ context.Context, payload []byte) error {
		var p task.EmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("unmarshal email payload: %w", err)
		}

		// TODO: replace with real email sending logic
		log.Infof("[task] sending email to=%s subject=%s", p.To, p.Subject)
		return nil
	}
}
