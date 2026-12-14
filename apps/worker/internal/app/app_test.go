package app

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
)

func TestWorkerQueueConfig(t *testing.T) {
	t.Setenv("TASK_CONCURRENCY", "")
	t.Setenv("TASK_QUEUES", "")
	t.Setenv("REDIS_KEY_PREFIX", "")

	defaultWeights := map[string]int{"critical": 3, "default": 2, "low": 1}
	for _, tt := range []struct {
		name        string
		yaml        string
		concurrency int
		queues      map[string]int
	}{
		{
			name:        "omitted",
			yaml:        "task:\n  concurrency: 4\n",
			concurrency: 4,
			queues:      defaultWeights,
		},
		{
			name:        "empty",
			yaml:        "task:\n  concurrency: 0\n  queues: []\n",
			concurrency: 10,
			queues:      defaultWeights,
		},
		{
			name:        "prefixed defaults",
			yaml:        "redis:\n  key_prefix: 'project-a:'\n",
			concurrency: 10,
			queues:      map[string]int{"project-a:critical": 3, "project-a:default": 2, "project-a:low": 1},
		},
		{
			name:        "explicit",
			yaml:        "task:\n  queues: [low, custom]\n",
			concurrency: 10,
			queues:      map[string]int{"low": 2, "custom": 1},
		},
		{
			name:        "prefixed custom queues",
			yaml:        "redis:\n  key_prefix: staging\ntask:\n  queues: [low, custom]\n",
			concurrency: 10,
			queues:      map[string]int{"staging:low": 2, "staging:custom": 1},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfgFile := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(cfgFile, []byte(tt.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := readConfig(cfgFile)
			if err != nil {
				t.Fatal(err)
			}
			worker := serverConfig(cfg.Task.Concurrency, cfg.Task.Queues, cfg.Redis.KeyPrefix, zap.NewNop().Sugar())
			if worker.Concurrency != tt.concurrency || !maps.Equal(worker.Queues, tt.queues) {
				t.Fatalf("configuration = %d, %v; want %d, %v", worker.Concurrency, worker.Queues, tt.concurrency, tt.queues)
			}
		})
	}
}
