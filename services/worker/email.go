package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/task"
)

func HandleEmailSend(ctx context.Context, payload []byte) error {
	var p task.EmailPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("unmarshal email payload: %w", err)
	}

	// TODO: replace with real email sending logic
	app.Log.Infof("[task] sending email to=%s subject=%s", p.To, p.Subject)
	return nil
}
