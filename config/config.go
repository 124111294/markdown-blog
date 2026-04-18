package config

import (
	"fmt"
	"os"
	"path/filepath"

	"markdown-blog/logger"
	"markdown-blog/markdown"

	"markdown-blog/servers"
	"markdown-blog/site"
	"markdown-blog/types"

	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// Config 定义应用的整体配置结构
// 通过 mapstructure 标签与 YAML 配置文件中的键对应
type Config struct {
	Server   servers.Config   `mapstructure:"server"`   // 服务器配置
	Markdown markdown.Config  `mapstructure:"markdown"` // Markdown 解析与目录配置
	Site     site.Config      `mapstructure:"site"`     // 站点基本信息配置
	Log      logger.LogConfig `mapstructure:"log"`      // 日志配置
	Analyzer types.Analyzer   `mapstructure:"analyzer"` // 统计分析配置 (如 Google Analytics)
	Gitalk   types.Gitalk     `mapstructure:"gitalk"`   // Gitalk 评论插件配置
}

// AppConfig 全局配置实例，供整个应用访问
var AppConfig *Config

// LoadConfig 加载应用程序配置
// 1. 尝试从当前目录或 ./config 目录读取 config.yaml
// 2. 如果文件不存在，则生成包含默认值的 config.yaml
// 3. 支持通过环境变量覆盖配置 (前缀: BLOG_)
func LoadConfig() error {
	configFileName := "config.yaml"
	defaultWritePath := filepath.Join(".", configFileName)

	v := initViper()

	err := v.ReadInConfig()

	if err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {

			if writeErr := generateAndWriteDefaultConfig(defaultWritePath); writeErr != nil {
				return fmt.Errorf("failed to write default config file to %s: %w", defaultWritePath, writeErr)
			}

			if err := v.ReadInConfig(); err != nil {
				return fmt.Errorf("failed to read newly generated config file: %w", err)
			}
		} else {
			return fmt.Errorf("fatal error config file: %w", err)
		}
	}

	if AppConfig == nil {
		AppConfig = &Config{}
	}

	if err := v.Unmarshal(AppConfig); err != nil {
		return fmt.Errorf("unable to decode into struct: %w", err)
	}

	return nil
}

// initViper 初始化并配置 Viper 实例
func initViper() *viper.Viper {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")

	// 添加配置搜索路径：当前目录 和 ./config 目录
	v.AddConfigPath(".")
	v.AddConfigPath("./config")

	// 设置环境变量前缀，允许通过环境变量覆盖配置 (例如: BLOG_SERVER_PORT=8080)
	v.SetEnvPrefix("BLOG")
	v.AutomaticEnv()

	return v
}

// generateAndWriteDefaultConfig 生成默认配置并写入指定路径
func generateAndWriteDefaultConfig(path string) error {
	defaultConfig := getDefaultConfig()
	return writeDefaultConfig(path, defaultConfig)
}

// getDefaultConfig 返回包含合理默认值的配置结构体
func getDefaultConfig() *Config {
	return &Config{
		Server:   servers.DefaultConfig,   // 服务器默认配置
		Site:     site.DefaultConfig,      // 站点默认配置
		Markdown: markdown.DefaultConfig,  // Markdown 模块默认配置
		Gitalk:   types.DefaultGitalk,     // Gitalk 默认配置
		Analyzer: types.DefaultAnalyzer,   // 分析器默认配置
		Log:      logger.DefaultLogConfig, // 日志默认配置
	}
}

// writeDefaultConfig 将配置结构体序列化为 YAML 格式并写入文件
func writeDefaultConfig(path string, cfg *Config) error {
	// 序列化为 YAML
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config to yaml: %w", err)
	}

	// 确保目标目录存在
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// 写入文件
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}
