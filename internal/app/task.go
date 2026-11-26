package app

import "github.com/kar1hsu/backplane/internal/pkg/task"

var TaskMgr *task.Manager

func InitTask(service Service) {
	redis := Cfg.Redis
	switch service {
	case ServiceAPI, ServiceAdmin:
		TaskMgr = &task.Manager{Client: task.NewClient(redis.Addr(), redis.Password, redis.DB)}
	case ServiceWorker:
		TaskMgr = task.NewManager(task.ManagerConfig{
			RedisAddr:     redis.Addr(),
			RedisPassword: redis.Password,
			RedisDB:       redis.DB,
			Concurrency:   Cfg.Task.Concurrency,
			Queues:        Cfg.Task.Queues,
			ErrorHandler: func(taskType string, err error) {
				Log.Errorw("task failed", "type", taskType, "err", err)
			},
		})
	case ServiceScheduler:
		TaskMgr = &task.Manager{Scheduler: task.NewScheduler(redis.Addr(), redis.Password, redis.DB)}
	}
	Log.Info("task manager initialized")
}
