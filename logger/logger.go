package logger

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/natefinch/lumberjack.v2"
)

// LogConfig 定义日志配置结构，解耦对 config 包的依赖
type LogConfig struct {
	Dir        string // 日志目录
	Level      string // 日志级别: DEBUG, INFO, WARN, ERROR
	MaxSize    int    // 单个日志文件最大大小 (MB)
	MaxBackups int    // 保留旧日志文件的最大数量
	MaxAge     int    // 保留旧日志文件的最大天数
	Compress   bool   // 是否压缩旧日志文件
}

// DefaultLogConfig 提供一套标准的默认日志配置
var DefaultLogConfig = LogConfig{
	Dir:        "cache/logs/",
	Level:      "DEBUG",
	MaxSize:    10, // MB
	MaxBackups: 3,
	MaxAge:     7, // days
	Compress:   false,
}

var (
	// Logger 全局日志实例
	Logger *slog.Logger

	// logWriter 当前使用的日志写入器
	logWriter *lumberjack.Logger

	// mu 保护日志初始化的并发安全
	mu sync.Mutex

	// initialized 标记是否已经初始化
	initialized bool
)

// Init 初始化日志系统
// 如果 cfg 为 nil，则使用 DefaultLogConfig。
// 该函数是线程安全的，且只会真正初始化一次。
func Init(cfg *LogConfig) error {
	mu.Lock()
	defer mu.Unlock()

	if initialized {
		// 如果已经初始化，可以选择忽略或返回错误，这里选择忽略以支持多次调用但只生效一次
		return nil
	}

	// 1. 处理配置，提供默认值
	if cfg == nil {
		// 使用预定义的默认配置副本，防止外部修改影响内部逻辑（虽然这里是值传递，但习惯上保持清晰）
		c := DefaultLogConfig
		cfg = &c
	}

	logDir := cfg.Dir
	if logDir == "" {
		logDir = DefaultLogConfig.Dir
	}

	maxSize := cfg.MaxSize
	if maxSize <= 0 {
		maxSize = DefaultLogConfig.MaxSize
	}

	maxBackups := cfg.MaxBackups
	if maxBackups <= 0 {
		maxBackups = DefaultLogConfig.MaxBackups
	}

	maxAge := cfg.MaxAge
	if maxAge <= 0 {
		maxAge = DefaultLogConfig.MaxAge
	}

	level := slog.LevelDebug
	switch cfg.Level {
	case "INFO":
		level = slog.LevelInfo
	case "WARN":
		level = slog.LevelWarn
	case "ERROR":
		level = slog.LevelError
	default:
		level = slog.LevelDebug
	}

	// 2. 确保目录存在
	if err := os.MkdirAll(logDir, 0755); err != nil {
		// 如果目录创建失败，暂时使用 stderr 输出错误，因为 Logger 还没准备好
		slog.Error("Failed to create log directory", "dir", logDir, "error", err)
		return err
	}

	logFileName := filepath.Join(logDir, "app.log")

	// 【跨平台兼容】将Windows路径分隔符统一转换为正斜杠
	// 原因：
	//   1. JSON日志可能被Linux/Mac系统上的分析工具处理
	//   2. URL和大多数配置文件使用正斜杠
	//   3. 保持日志格式在所有平台上一致
	if os.PathSeparator == '\\' {
		logFileName = filepath.ToSlash(logFileName)
	}

	// 3. 初始化 lumberjack
	logWriter = &lumberjack.Logger{
		Filename:   logFileName,
		MaxSize:    maxSize,
		MaxBackups: maxBackups,
		MaxAge:     maxAge,
		Compress:   cfg.Compress,
		LocalTime:  true,
	}

	// 4. 初始化 slog（使用JSON格式）
	// JSON格式优势：
	//   1. 结构化数据，便于日志分析工具解析（如ELK、Grafana Loki）
	//   2. 字段类型明确，支持数值、布尔等类型的精确查询
	//   3. 易于机器处理，适合自动化日志聚合和监控
	Logger = slog.New(slog.NewJSONHandler(logWriter, &slog.HandlerOptions{
		Level: level,
	}))
	slog.SetDefault(Logger)

	initialized = true

	// 记录初始化成功日志
	Logger.Info("Logger initialized successfully",
		"file", logFileName,
		"level", level.String(),
		"maxSize", maxSize,
		"maxBackups", maxBackups,
		"maxAge", maxAge,
		"compress", cfg.Compress)

	return nil
}

// Close 关闭日志写入器
func Close() {
	mu.Lock()
	defer mu.Unlock()

	if logWriter != nil {
		logWriter.Close()
		logWriter = nil
	}
}
