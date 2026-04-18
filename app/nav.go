package app

import (
	"html/template"
	"markdown-blog/config"
	"markdown-blog/logger"
	"markdown-blog/markdown"
	"markdown-blog/utils"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatih/structs"
	"github.com/kataras/iris/v12"
)

var (
	// LayoutFile 定义默认的布局模板文件路径
	LayoutFile = "layouts/layout.html"
)

// getMdDir 获取 Markdown 源文件的根目录路径
func getMdDir() string {
	cfg := markdown.GetConfig()
	if cfg == nil {
		return ""
	}
	return cfg.Dir
}

// getFirstArticlePath 获取第一个可用的文章路径
// 返回：Markdown文件的相对路径（不含.md后缀），如 "docs/intro"
// 用途：登录成功后自动跳转到第一篇文章
// 注意：会跳过被配置为忽略的文件（如README.md）
func getFirstArticlePath() string {
	mdCfg := markdown.GetConfig()
	if mdCfg == nil {
		return ""
	}

	mdDir := getMdDir()
	if mdDir == "" {
		return ""
	}

	// 扫描目录找到第一个 .md 文件
	var firstFile string
	err := filepath.Walk(mdDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			logger.Logger.Warn("Error walking directory", "path", path, "error", err)
			return nil // 继续处理其他文件
		}

		// 检查是否是文件且以.md结尾
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(info.Name()), ".md") {
			// 计算相对路径
			relPath, err := filepath.Rel(mdDir, path)
			if err != nil {
				logger.Logger.Warn("Failed to get relative path", "path", path, "error", err)
				return nil
			}

			// 去掉 .md 后缀
			relPathWithoutExt := relPath[:len(relPath)-3]

			// 检查是否应该忽略此文件
			if !markdown.ShouldIgnoreFile(relPathWithoutExt) {
				firstFile = relPathWithoutExt
				return filepath.SkipAll // 找到第一个就停止遍历
			}
		}
		return nil
	})

	if err != nil {
		logger.Logger.Warn("Failed to walk markdown directory", "dir", mdDir, "error", err)
	}

	return firstFile
}

// searchActiveNav 递归查找并标记激活的导航节点
func searchActiveNav(node *utils.Node, activeNav string) {
	if node == nil {
		return
	}

	// 标准化比较：统一去除前后空格和前导斜杠
	nodeLink := strings.TrimPrefix(node.Link, "/")
	activePath := strings.TrimPrefix(activeNav, "/")

	// 解码链接并进行比较
	linkStr, _ := url.QueryUnescape(nodeLink)
	if !node.IsDir && linkStr == activePath {
		node.Active = "active" // 标记为激活状态
		return
	}

	// 递归搜索子节点
	for _, v := range node.Children {
		searchActiveNav(v, activeNav)
	}
}

// getFirstNav 递归获取第一个非目录节点（即第一个文章链接）
func getFirstNav(node utils.Node) utils.Node {
	if !node.IsDir {
		return node
	}
	if len(node.Children) > 0 {
		return getFirstNav(*node.Children[0])
	}
	return node
}

// InjectUserDataMiddleware 注入用户数据到上下文的中间件
// 功能：
//  1. 验证用户登录状态（复用ValidateSession）
//  2. 获取用户角色和权限
//  3. 将用户信息存入上下文，供后续中间件和Handler使用
//
// 注意：此中间件不阻止请求执行，仅注入数据；真正的权限校验由RequirePermission中间件负责
func InjectUserDataMiddleware(ctx iris.Context) {
	username := ctx.GetCookie(CookieAuthUser)
	token := ctx.GetCookie(CookieAuthToken)
	isLoggedIn := false
	role := ""
	var permissions []string

	// 验证Session有效性（与AuthMiddleware保持一致的逻辑）
	if username != "" && token != "" {
		session, err := ValidateSession(token)
		if err == nil && session != nil && session.Username == username {
			user, err := GetUser(username)
			if err == nil && user != nil {
				role = user.Role
				isLoggedIn = true

				// 获取用户角色的权限列表
				roles, err := GetUserRoles(username)
				if err == nil && len(roles) > 0 {
					permissions = roles[0].Permissions
				}
			} else {
				// 用户不存在或查询失败，清除无效Cookie
				clearInvalidAuthCookies(ctx, "user_not_found_injection")
			}
		} else {
			// Session无效或不匹配，清除Cookie
			clearInvalidAuthCookies(ctx, "invalid_session_injection")
		}
	}

	// 获取系统配置（如是否允许注册）
	config := GetSystemConfigFromMemory()
	useRegister := !config.DisableRegister

	// 将用户数据注入上下文（供后续中间件使用）
	ctx.Values().Set("UseRegister", useRegister)
	ctx.Values().Set("IsLoggedIn", isLoggedIn)
	ctx.Values().Set("CurrentUsername", username)
	ctx.Values().Set("CurrentRole", role)
	ctx.Values().Set("CurrentPermissions", permissions)

	ctx.Next()
}

// injectViewDataMiddleware 注入通用视图数据的中间件
func InjectViewDataMiddleware(ctx iris.Context) {
	// 获取之前 InjectUserDataMiddleware 设置的状态
	ctx.ViewData("UseRegister", ctx.Values().GetBoolDefault("UseRegister", true)) // 是否启用注册功能
	ctx.ViewData("IsLoggedIn", ctx.Values().GetBoolDefault("IsLoggedIn", false))
	ctx.ViewData("CurrentUsername", ctx.Values().GetStringDefault("CurrentUsername", ""))
	ctx.ViewData("CurrentRole", ctx.Values().GetStringDefault("CurrentRole", ""))

	// 1. 处理权限相关数据
	injectPermissionFlags(ctx)

	// 2. 处理通用配置和导航数据
	injectCommonViewData(ctx)

	// 3. 设置默认布局模板
	ctx.ViewLayout(LayoutFile)

	// 4. 继续执行后续处理程序
	ctx.Next()
}

// injectCommonViewData 注入站点配置、导航等通用视图数据
func injectCommonViewData(ctx iris.Context) {
	cfg := config.AppConfig
	if cfg == nil {
		return
	}

	// 1. 获取当前激活的导航路径
	activeNav := getActiveNav(ctx)

	// 2. 构建导航菜单数据
	navs, firstNav := getNavs(activeNav)

	// 3. 计算第一个有效链接，用于默认首页跳转
	var firstLink string
	if firstNav.Link != "" {
		firstLink = utils.CustomURLEncode(strings.TrimPrefix(firstNav.Link, "/"))
	}

	// 4. 确定首页索引路径：优先使用配置中的 Index，若为空则使用第一个导航链接
	currentIndex := cfg.Site.Index
	if currentIndex == "" && firstLink != "" {
		currentIndex = firstLink
	}

	// 5. 配置 Gitalk 评论插件 ID
	gitalkCfg := cfg.Gitalk
	gitalkCfg.Id = utils.MD5(activeNav)

	// 6. 向视图上下文注入通用数据
	ctx.ViewData("Gitalk", gitalkCfg)
	ctx.ViewData("Analyzer", cfg.Analyzer) // 统计分析代码
	ctx.ViewData("Site", cfg.Site)         // 站点
	ctx.ViewData("Nav", navs)              // 导航菜单列表
	ctx.ViewData("ActiveNav", activeNav)   // 当前激活的导航项
	ctx.ViewData("Index", currentIndex)    // 首页链接
}

// getActiveNav 从请求上下文或配置中获取当前激活的导航路径
func getActiveNav(ctx iris.Context) string {
	f := ctx.Params().Get("f")

	// 如果 f 为空或是根路径，尝试使用配置的首页或第一个文章
	if f == "" || f == "/" {
		// 优先使用配置中的 Index
		if config.AppConfig != nil && config.AppConfig.Site.Index != "" {
			return config.AppConfig.Site.Index
		}

		// 如果配置为空，返回空字符串，让 articleHandler 处理默认逻辑
		return ""
	}

	return f
}

// getNavs 构建导航菜单数据
// 返回：导航菜单列表 map 和第一个导航节点
func getNavs(activeNav string) ([]map[string]interface{}, utils.Node) {
	mdCfg := markdown.GetConfig()
	if mdCfg == nil {
		return []map[string]interface{}{}, utils.Node{}
	}

	var option utils.Option
	option.RootPath = []string{getMdDir()} // 设置扫描根目录
	option.SubFlag = true                  // 递归扫描子目录
	option.IgnorePath = mdCfg.IgnorePaths  // 设置忽略的路径

	// 构建忽略文件列表
	ignoreFilesSlice := markdown.GetDefaultIgnoreFiles()
	if config.AppConfig != nil && config.AppConfig.Markdown.IgnoreFiles != nil {
		ignoreFilesSlice = append(ignoreFilesSlice, config.AppConfig.Markdown.IgnoreFiles...)
	}
	option.IgnoreFile = ignoreFilesSlice

	// 使用工具包探索目录结构生成树
	tree, err := utils.Explorer(option)
	if err != nil {
		logger.Logger.Error("Failed to explore directory", "error", err)
		return []map[string]interface{}{}, utils.Node{}
	}

	navs := make([]map[string]interface{}, 0)
	if len(tree.Children) == 0 {
		return navs, utils.Node{}
	}

	// 遍历目录树，提取二级目录下的文件作为导航项
	for _, v := range tree.Children {
		for _, item := range v.Children {
			// 标记当前激活的导航项
			searchActiveNav(item, activeNav)
			// 将节点结构体转换为 Map 以便模板渲染
			navs = append(navs, structs.Map(item))
		}
	}

	// 获取第一个有效的导航节点（用于默认首页）
	var firstNav utils.Node
	if len(tree.Children) > 0 && len(tree.Children[0].Children) > 0 {
		firstNav = getFirstNav(*tree.Children[0])
	}

	return navs, firstNav
}

// serveFileHandler 处理公共静态文件服务的请求
func serveFileHandler(ctx iris.Context) {

	f := ctx.Params().Get("f")

	// 安全清洗路径，防止目录遍历攻击
	cleanF := filepath.Clean(f)
	if strings.Contains(cleanF, "..") {
		ctx.StatusCode(403)
		return
	}

	mdCfg := markdown.GetConfig()
	publicDir := mdCfg.PublicDir
	if publicDir == "" {
		publicDir = "public"
	}

	// 构建文件的绝对路径
	filePath := filepath.Join(publicDir, cleanF)

	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		ctx.StatusCode(403)
		return
	}

	// 【建议添加】设置缓存控制头 (例如缓存 24 小时)
	ctx.Header("Cache-Control", "public, max-age=86400")

	// serving 文件
	ctx.ServeFile(absFilePath)
}

// articleHandler 处理 Markdown 文章渲染请求，同时也处理同目录下的图片直接访问
func articleHandler(ctx iris.Context) {
	f := getActiveNav(ctx)

	// 如果 f 为空，自动选择第一个文章
	if f == "" {
		f = getFirstArticlePath()
		if f == "" {
			ctx.StatusCode(404)
			ctx.ViewData("Title", "未找到文章")
			ctx.ViewData("Article", "<p>暂无文章内容</p>")
			ctx.View("index.html")
			return
		}
		// 更新上下文的参数，确保导航高亮正确
		ctx.Params().Set("f", f)
	}

	// 1. 安全检查
	cleanF := filepath.Clean(f)
	if strings.Contains(cleanF, "..") {
		ctx.StatusCode(403)
		return
	}

	// 2. 构建可能的图片/静态文件路径 (不加 .md 后缀)
	// 假设图片与 markdown 文件在同一根目录下，或者在子目录中
	staticFilePath := filepath.Join(getMdDir(), cleanF)
	ext := strings.ToLower(filepath.Ext(staticFilePath))
	// 文件存在，则直接 serving 文件
	if ext != "" {
		if _, err := os.Stat(staticFilePath); err == nil {
			// 设置缓存头
			ctx.Header("Cache-Control", "public, max-age=86400")
			ctx.ServeFile(staticFilePath)
			return
		}
	}

	// 3. 检查公共文件夹中的文件是否存在
	publicDir := markdown.GetConfig().PublicDir
	if publicDir != "" {
		publicFilePath := filepath.Join(publicDir, cleanF)
		if _, err := os.Stat(publicFilePath); err == nil {
			// 设置缓存头
			ctx.Header("Cache-Control", "public, max-age=86400")
			ctx.ServeFile(publicFilePath)
			return
		}
	}

	// 检查文件是否应当被忽略（如 README.md 等）
	if markdown.ShouldIgnoreFile(f) {
		ctx.StatusCode(404)
		return
	}

	// 构建 Markdown 文件完整路径
	mdfile := filepath.Join(getMdDir(), cleanF+".md")

	absMdFile, err := filepath.Abs(mdfile)
	// 校验文件路径是否在 Markdown 根目录下，防止非法访问
	if err != nil || !strings.HasPrefix(absMdFile, getMdDir()) {
		ctx.StatusCode(403)
		return
	}

	// 检查 Markdown 文件是否存在
	_, err = os.Stat(absMdFile)
	if err != nil {
		ctx.StatusCode(404)
		logger.Logger.Error("Not Found", "path", ctx.Path(), "file", absMdFile, "error", err)
		return
	}

	// 读取文件内容
	bytes, err := os.ReadFile(absMdFile)
	if err != nil {
		ctx.StatusCode(500)
		logger.Logger.Error("ReadFile Error", "path", ctx.Path(), "file", absMdFile, "error", err)
		return
	}

	// 提取标题：取路径最后一部分作为标题
	tmp := strings.Split(cleanF, "/")
	title := tmp[len(tmp)-1]

	mainTitle := "My Blog" // 默认标题
	if config.AppConfig != nil {
		mainTitle = config.AppConfig.Site.Title
	}
	// 设置页面标题：文章标题 - 站点标题
	ctx.ViewData("Title", title+" - "+mainTitle)
	// 渲染 Markdown 内容为 HTML 并注入视图
	ctx.ViewData("Article", markdown.Render(bytes))

	// 渲染 index.html 模板
	ctx.View("index.html")
}

// articleAPIHandler 处理文章内容的 API 请求（返回 JSON 格式）
// 【注意】此函数已定义但尚未在路由中注册，如需使用请在 app.go 中添加对应路由
// 用途：为前端 AJAX 请求提供文章内容，支持动态加载而无须刷新页面
func articleAPIHandler(ctx iris.Context) {
	f := getActiveNav(ctx)

	// 1. 安全检查：清理路径并防止目录遍历攻击
	cleanF := filepath.Clean(f)
	if strings.Contains(cleanF, "..") {
		ctx.StatusCode(403)
		ctx.JSON(map[string]interface{}{
			"success": false,
			"message": "非法路径",
		})
		return
	}

	// 检查文件是否应当被忽略（如 README.md 等系统文件）
	if markdown.ShouldIgnoreFile(f) {
		ctx.StatusCode(404)
		ctx.JSON(map[string]interface{}{
			"success": false,
			"message": "文章不存在",
		})
		return
	}

	// 构建 Markdown 文件完整路径
	mdfile := filepath.Join(getMdDir(), cleanF+".md")

	absMdFile, err := filepath.Abs(mdfile)
	// 校验文件路径是否在 Markdown 根目录下，防止非法访问
	if err != nil || !strings.HasPrefix(absMdFile, getMdDir()) {
		ctx.StatusCode(403)
		ctx.JSON(map[string]interface{}{
			"success": false,
			"message": "无权访问",
		})
		return
	}

	// 检查 Markdown 文件是否存在
	_, err = os.Stat(absMdFile)
	if err != nil {
		ctx.StatusCode(404)
		ctx.JSON(map[string]interface{}{
			"success": false,
			"message": "文章不存在",
		})
		logger.Logger.Error("Not Found", "path", ctx.Path(), "file", absMdFile, "error", err)
		return
	}

	// 读取文件内容
	bytes, err := os.ReadFile(absMdFile)
	if err != nil {
		ctx.StatusCode(500)
		ctx.JSON(map[string]interface{}{
			"success": false,
			"message": "读取文件失败",
		})
		logger.Logger.Error("ReadFile Error", "path", ctx.Path(), "file", absMdFile, "error", err)
		return
	}

	// 提取标题：取路径最后一部分作为标题
	tmp := strings.Split(cleanF, "/")
	title := tmp[len(tmp)-1]

	// 渲染 Markdown 内容为 HTML
	htmlContent := markdown.Render(bytes)

	// 返回 JSON 响应
	ctx.JSON(map[string]interface{}{
		"success": true,
		"title":   title,
		"content": htmlContent,
	})
}

// rewardHandler 处理打赏作者页面请求
// 该页面从 public/reward/reward.md 读取 Markdown 内容并渲染为 HTML
func rewardHandler(ctx iris.Context) {
	mdCfg := markdown.GetConfig()
	if mdCfg == nil {
		ctx.StatusCode(500)
		ctx.ViewData("Title", "系统错误")
		ctx.ViewData("Article", "<p>配置加载失败</p>")
		ctx.View("index.html")
		return
	}

	// 构建打赏页面的文件路径: public/reward.md
	rewardPath := filepath.Join(mdCfg.PublicDir, "reward.md")

	var content string
	var pageTitle = "打赏作者"

	// 尝试读取 Markdown 文件
	bytes, err := os.ReadFile(rewardPath)
	if err != nil {

		// 文件不存在时显示默认提示内容
		content = `
		<div style="text-align: center; padding: 50px 20px;">
			<h2>💝 打赏作者</h2>
			<p>感谢您的支持！打赏页面内容尚未配置。</p>
			<p style="color: #999; margin-top: 30px;">请在 <code>public/</code> 目录下创建以下文件：</p>
			<ul style="list-style: none; padding: 0; color: #666;">
				<li><strong>reward.md</strong> - 打赏页面内容（Markdown格式）</li>
			</ul>
			<p style="margin-top: 20px; color: #999;">图片资源可以放在同一目录下，例如：</p>
			<ul style="list-style: none; padding: 0; color: #666;">
				<li>wechat-reward.png (微信打赏二维码)</li>
				<li>alipay-reward.png (支付宝打赏二维码)</li>
			</ul>
		</div>
		`
	} else {
		// 渲染 Markdown 为 HTML
		content = string(markdown.Render(bytes))
	}

	// 设置页面标题
	mainTitle := "My Blog" // 默认标题
	if config.AppConfig != nil {
		mainTitle = config.AppConfig.Site.Title
	}
	ctx.ViewData("Title", pageTitle+" - "+mainTitle)

	// 注入文章内容
	ctx.ViewData("Article", template.HTML(content))

	// 渲染模板
	ctx.View("index.html")
}
