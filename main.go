package main

import (
	"embed"
	"fmt"
	"markdown-blog/app"
)

// 版本信息，通过 ldflags 在编译时注入
var Version = "dev"

//go:embed web/assets/*
var assetsFS embed.FS

//go:embed web/views/*
var viewsFS embed.FS

func main() {
	fmt.Printf("Markdown-Blog v%s 启动中...\n", Version)

	// 赋值嵌入的文件系统
	app.AssetsFS = assetsFS
	app.ViewsFS = viewsFS

	app.RunWeb()

}
