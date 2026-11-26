package logging

import (
	"os"
	"path/filepath"

	"github.com/kar1hsu/backplane/internal/config"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// New writes the service's logs to stdout and its own rotating file.
func New(service string, cfg config.LogConfig) (*zap.SugaredLogger, func()) {
	level := zapcore.InfoLevel
	switch cfg.Level {
	case "debug":
		level = zapcore.DebugLevel
	case "warn":
		level = zapcore.WarnLevel
	case "error":
		level = zapcore.ErrorLevel
	}

	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.TimeKey = "time"
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	encoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder

	var encoder zapcore.Encoder
	if cfg.Format == "json" {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	}

	fileWriter := &lumberjack.Logger{
		Filename:   filepath.Join(cfg.Directory, service+".log"),
		MaxSize:    cfg.MaxSize,
		MaxBackups: cfg.MaxBackups,
		MaxAge:     cfg.MaxAge,
		Compress:   true, // 轮转的旧日志 gzip 压缩，省磁盘
		LocalTime:  true, // 轮转文件名用本地时间，与业务时区一致
	}

	core := zapcore.NewTee(
		zapcore.NewCore(encoder, zapcore.AddSync(os.Stdout), level),
		zapcore.NewCore(encoder, zapcore.AddSync(fileWriter), level),
	)

	logger := zap.New(core, zap.AddCaller(), zap.Fields(zap.String("service", service)))
	return logger.Sugar(), func() {
		_ = logger.Sync()
		_ = fileWriter.Close()
	}
}
