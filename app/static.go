package app

import (
	"embed"
	"io/fs"
	"markdown-blog/logger"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/view"
)

var (

	// AssetsFS 嵌入的前端静态资源文件系统 (CSS, JS, Images等)
	AssetsFS embed.FS
	// ViewsFS 嵌入的前端视图模板文件系统 (HTML templates)
	ViewsFS embed.FS
)

// getStatic 获取嵌入的静态资源文件系统子集
func getStatic() interface{} {
	subFS, err := fs.Sub(AssetsFS, "web/assets")
	if err != nil {
		logger.Logger.Error("Failed to sub assets FS", "error", err)
		panic(err)
	}
	return subFS
}

// getTmpl 获取嵌入的视图模板文件系统并配置 HTML 引擎
func getTmpl() *view.HTMLEngine {
	subFS, err := fs.Sub(ViewsFS, "web/views")
	if err != nil {
		logger.Logger.Error("Failed to sub views FS", "error", err)
		panic(err)
	}

	// Reload(true) 表示在开发模式下每次请求重新加载模板，便于调试
	engine := iris.HTML(subFS, ".html").Reload(true)

	// 【新增】注册 hasPermission 模板函数
	// perms: 当前用户的权限列表 ([]string)
	// requiredPerm: 需要检查的权限ID (string)
	engine.AddFunc("hasPermission", func(perms []string, requiredPerm string) bool {
		for _, p := range perms {
			if p == requiredPerm {
				return true
			}
		}
		return false
	})

	return engine
}
