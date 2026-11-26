package app

import (
	"maps"
	"testing"

	"go.uber.org/zap"
)

func TestServerConfigQueueWeights(t *testing.T) {
	log := zap.NewNop().Sugar()
	cfg := serverConfig(4, []string{"critical", "default", "low"}, log)
	want := map[string]int{"critical": 3, "default": 2, "low": 1}
	if cfg.Concurrency != 4 || !maps.Equal(cfg.Queues, want) {
		t.Fatalf("configuration = %d, %v; want 4, %v", cfg.Concurrency, cfg.Queues, want)
	}

	cfg = serverConfig(0, nil, log)
	want = map[string]int{"default": 1}
	if cfg.Concurrency != 10 || !maps.Equal(cfg.Queues, want) {
		t.Fatalf("fallback configuration = %d, %v; want 10, %v", cfg.Concurrency, cfg.Queues, want)
	}
}
