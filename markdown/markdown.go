package markdown

import (
	"fmt"
	"html/template"
	"markdown-blog/utils"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"github.com/russross/blackfriday/v2"
)

const (
	// TocPrefix Markdown 目录前缀标记
	TocPrefix = "[toc]"
)

var (
	CacheExp  time.Duration // 默认缓存过期时间
	PublicDir string        // 静态资源公共目录

	// sanitizer 复用 HTML 清洗策略
	sanitizer *bluemonday.Policy

	// runtimeConfig 保存初始化后的配置
	runtimeConfig *Config

	// configMutex 用于保护 runtimeConfig 的读写
	configMutex sync.RWMutex

	// defaultIgnoreFiles 默认忽略的文件名集合
	defaultIgnoreFiles = map[string]struct{}{}
)

// Config 存储 Markdown 模块所需的运行时配置
type Config struct {
	Dir          string   // Markdown 文件根目录绝对路径
	PublicDir    string   // 静态资源公共目录
	CacheMinutes int      // 缓存过期时间
	IgnorePaths  []string // 忽略的路径列表
	IgnoreFiles  []string // 忽略的路径列表

}

var DefaultConfig = Config{
	Dir:          "./md",
	PublicDir:    "public",
	CacheMinutes: 3,
	IgnorePaths:  []string{"demo"},
	IgnoreFiles:  []string{"demo.md"},
}

func init() {
	// 初始化 HTML sanitizer
	sanitizer = bluemonday.UGCPolicy()
	sanitizer.AllowElements("span")
	sanitizer.AllowAttrs("style").OnElements("span")
}

// Init 初始化 Markdown 模块
// mdDir: Markdown 文件目录 (必填)
// cacheMinutes: 缓存分钟数 (0 则使用默认值)
// publicDir: 静态资源公共目录 (空则使用默认值)
// extraIgnorePaths: 额外忽略的路径
func Init(cfg *Config) error {
	if strings.TrimSpace(cfg.Dir) == "" {
		return fmt.Errorf("markdown files folder cannot be empty")
	}

	absDir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for MdDir: %w", err)
	}

	// 应用用户提供的配置覆盖默认值
	if cfg.CacheMinutes > 0 {
		CacheExp = time.Duration(cfg.CacheMinutes) * time.Minute
	}

	if strings.TrimSpace(cfg.PublicDir) != "" {
		PublicDir = cfg.PublicDir
		cfg.IgnorePaths = append(cfg.IgnorePaths, PublicDir)
	}

	// 去重处理：移除 IgnorePaths 中可能存在的重复项
	uniquePaths := make(map[string]bool)
	var dedupedPaths []string
	for _, path := range cfg.IgnorePaths {
		if !uniquePaths[path] {
			uniquePaths[path] = true
			dedupedPaths = append(dedupedPaths, path)
		}
	}
	cfg.IgnorePaths = dedupedPaths

	cfg.Dir = absDir

	configMutex.Lock()
	runtimeConfig = cfg
	configMutex.Unlock()

	utils.EnsureDir(cfg.Dir, 0755)
	return nil
}

// GetConfig 获取运行时配置
func GetConfig() *Config {
	configMutex.RLock()
	defer configMutex.RUnlock()
	return runtimeConfig
}

// ShouldIgnoreFile 检查文件名是否应该被忽略
func ShouldIgnoreFile(filename string) bool {
	_, ok := defaultIgnoreFiles[filename]
	return ok
}

// GetDefaultIgnoreFiles 返回默认忽略的文件列表（用于 utils.Explorer）
func GetDefaultIgnoreFiles() []string {
	files := make([]string, 0, len(defaultIgnoreFiles))
	for k := range defaultIgnoreFiles {
		files = append(files, k)
	}
	return files
}

// Render 将 Markdown 字节切片转换为安全的 HTML
func Render(content []byte) template.HTML {
	if len(content) == 0 {
		return ""
	}

	strs := string(content)
	var htmlFlags blackfriday.HTMLFlags

	// 处理 TOC 前缀
	if strings.HasPrefix(strs, TocPrefix) {
		htmlFlags |= blackfriday.TOC
		strs = strs[len(TocPrefix):]
		if !strings.HasPrefix(strs, "\n") && !strings.HasPrefix(strs, "\r\n") {
			strs = "\n" + strs
		}
	}

	renderer := blackfriday.NewHTMLRenderer(blackfriday.HTMLRendererParameters{
		Flags: htmlFlags,
	})

	// 统一换行符
	unix := strings.ReplaceAll(strs, "\r\n", "\n")

	// 执行 Markdown 解析
	unsafe := blackfriday.Run([]byte(unix),
		blackfriday.WithRenderer(renderer),
		blackfriday.WithExtensions(blackfriday.CommonExtensions))

	// 清洗 HTML
	html := sanitizer.SanitizeBytes(unsafe)

	return template.HTML(html)
}
