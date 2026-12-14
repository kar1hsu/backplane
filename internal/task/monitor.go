package task

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	HeartbeatInterval = 10 * time.Second
	heartbeatTTL      = 3 * HeartbeatInterval
	historyLimit      = 100
	// Discard observations for a deployment that has stopped reporting.
	historyTTL = 7 * 24 * time.Hour
)

// Monitor shares observations between the task processes and Admin. These
// keys are independent of Asynq's queue state and never control task delivery.
type Monitor struct {
	Queues                           QueueNames
	client                           *redis.Client
	schedulers, activity, executions string
}

func NewMonitor(client *redis.Client, keyPrefix string) *Monitor {
	prefix := keyPrefix + "task:monitor:"
	return &Monitor{
		Queues: NewQueueNames(keyPrefix), client: client,
		schedulers: prefix + "schedulers", activity: prefix + "activity", executions: prefix + "executions",
	}
}

type SchedulerInstance struct {
	ID          string    `json:"id"`
	HeartbeatAt time.Time `json:"heartbeat_at"`
}

// Execution represents one handler attempt. It intentionally has no payload.
// Deleted is set only for cleanups that reached the deletion step, even for zero rows.
type Execution struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Queue      string    `json:"queue"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
	Deleted    *int64    `json:"deleted"`
	Retried    int       `json:"retried"`
}

// Redis 6.0 lacks ZADD GT. Keep both the per-instance and shared timestamps
// monotonic when heartbeats arrive out of order.
const updateHeartbeat = `
local previous = redis.call('ZSCORE', KEYS[1], ARGV[1])
if not previous or tonumber(previous) < tonumber(ARGV[2]) then
    redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])
end
return 1
`

func (m *Monitor) Heartbeat(ctx context.Context, instance string, at time.Time) error {
	_, err := m.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.ZRemRangeByScore(ctx, m.schedulers, "-inf", strconv.FormatInt(at.Add(-heartbeatTTL).UnixMilli(), 10))
		p.Eval(ctx, updateHeartbeat, []string{m.schedulers}, instance, at.UnixMilli())
		p.Expire(ctx, m.schedulers, heartbeatTTL)
		// Keep the last heartbeat visible after the last instance exits.
		p.Eval(ctx, updateHeartbeat, []string{m.activity}, "heartbeat", at.UnixMilli())
		p.Expire(ctx, m.activity, historyTTL)
		return nil
	})
	return err
}

func (m *Monitor) Leave(ctx context.Context, instance string) error {
	return m.client.ZRem(ctx, m.schedulers, instance).Err()
}

func (m *Monitor) Dispatched(ctx context.Context, name string, at time.Time) error {
	_, err := m.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.ZAdd(ctx, m.activity, redis.Z{Score: float64(at.UnixMilli()), Member: "dispatch:" + name})
		p.Expire(ctx, m.activity, historyTTL)
		return nil
	})
	return err
}

// Record accepts the physical queue from Asynq and stores only the local name.
func (m *Monitor) Record(ctx context.Context, run Execution) error {
	name, ok := m.Queues.Logical(run.Queue)
	if !ok {
		return fmt.Errorf("execution queue %q does not belong to this project", run.Queue)
	}
	run.Queue = name
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	_, err = m.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.LPush(ctx, m.executions, data)
		p.LTrim(ctx, m.executions, 0, historyLimit-1)
		p.Expire(ctx, m.executions, historyTTL)
		return nil
	})
	return err
}

// Schedulers filters by age on read, even if no live process prunes stale members.
func (m *Monitor) Schedulers(ctx context.Context, now time.Time) ([]SchedulerInstance, error) {
	values, err := m.client.ZRevRangeByScoreWithScores(ctx, m.schedulers, &redis.ZRangeBy{
		Min: "(" + strconv.FormatInt(now.Add(-heartbeatTTL).UnixMilli(), 10), Max: "+inf",
	}).Result()
	if err != nil {
		return nil, err
	}
	instances := make([]SchedulerInstance, 0, len(values))
	for _, value := range values {
		instances = append(instances, SchedulerInstance{ID: value.Member.(string), HeartbeatAt: time.UnixMilli(int64(value.Score))})
	}
	return instances, nil
}

type History struct {
	LastHeartbeat *time.Time
	Dispatched    map[string]time.Time
	Executions    []Execution
}

func (m *Monitor) History(ctx context.Context) (History, error) {
	pipe := m.client.Pipeline()
	activity := pipe.ZRangeWithScores(ctx, m.activity, 0, -1)
	records := pipe.LRange(ctx, m.executions, 0, historyLimit-1)
	if _, err := pipe.Exec(ctx); err != nil {
		return History{}, err
	}
	history := History{Dispatched: map[string]time.Time{}, Executions: make([]Execution, 0, len(records.Val()))}
	for _, value := range activity.Val() {
		at := time.UnixMilli(int64(value.Score))
		name := value.Member.(string)
		if name == "heartbeat" {
			history.LastHeartbeat = &at
		} else if plan, ok := strings.CutPrefix(name, "dispatch:"); ok {
			history.Dispatched[plan] = at
		}
	}
	for _, raw := range records.Val() {
		var item Execution
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			return History{}, fmt.Errorf("decode task execution: %w", err)
		}
		history.Executions = append(history.Executions, item)
	}
	return history, nil
}
