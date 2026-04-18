package app

import (
	"fmt"
	"strconv"

	"markdown-blog/api"
	"markdown-blog/config"
	"markdown-blog/logger"
	"markdown-blog/markdown" // 确保引入 markdown 处理模块

	"github.com/kataras/iris/v12"
)

// RunWeb 启动 Web 服务器的主入口函数
func RunWeb() error {
	// 1. 加载应用程序配置
	if err := config.LoadConfig(); err != nil {
		return fmt.Errorf("load config failed: %w", err)
	}
	cfg := config.AppConfig

	// 2. 初始化日志系统
	if err := logger.Init(&cfg.Log); err != nil {
		return fmt.Errorf("init logger failed: %w", err)
	}

	// 3. 初始化 Markdown 模块
	if err := markdown.Init(&cfg.Markdown); err != nil {
		logger.Logger.Error("Failed to init markdown module", "error", err)
		return fmt.Errorf("init markdown failed: %w", err)
	}

	// 4. 初始化用户数据库
	// 数据库文件存放在当前目录下的
	if err := InitDB(&cfg.Server); err != nil {
		logger.Logger.Error("Failed to init user db", "error", err)
		return fmt.Errorf("init user db failed: %w", err)
	}
	defer CloseDB()

	// 启动定时清理过期 Session 的协程
	CleanupExpiredSessionsTicker()
	// 加载权限缓存到内存
	RefreshPermissionCache()
	// 加载系统配置到内存（建议在程序启动时调用一次，以及在更新配置后调用）
	LoadSystemConfigToMemory()

	// 5. 创建 Iris 应用实例
	app := iris.New()

	// 注册视图引擎（HTML模板）
	app.RegisterView(getTmpl())
	// 注册全局错误处理页面
	app.OnErrorCode(iris.StatusNotFound, api.NotFound)
	app.OnErrorCode(iris.StatusInternalServerError, api.InternalServerError)

	// 注册全局中间件
	app.Use(InjectUserDataMiddleware)
	app.Use(InjectViewDataMiddleware)

	// 7. 设置静态资源和路由
	app.Favicon("./favicon.ico")
	app.HandleDir("/static", getStatic())

	// 系统配置管理页面
	app.Get("/admin/systems", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("system_manager.html")
	})

	//数据库管理 API
	systemParty := app.Party("/api/systems")
	{

		// 更新系统配置 API
		systemParty.Get("/config", RequirePermission(PermissionSystemConfig), HandleGetSystemConfig)
		// 更新系统配置 API
		systemParty.Post("/config", RequirePermission(PermissionSystemConfig), HandleUpdateSystemConfig)
	}

	// 数据库管理
	app.Get("/admin/datas", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("data_manager.html")
	})

	//数据库管理 API
	dataParty := app.Party("/api/datas")
	{
		// 导出接口
		dataParty.Get("/export/{bucket}", RequirePermission(PermissionDataExport), HandleExportToExcel)

		// 导入接口
		dataParty.Post("/import/{bucket}", RequirePermission(PermissionDataImport), HandleImportFromExcel)
	}

	// 注册页面
	app.Get("/auth/register", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("auth_register.html")
	})
	// 登录页面
	app.Get("/auth/login", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("auth_login.html")
	})
	// 密码页面
	app.Get("/auth/password", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("auth_password.html")
	})
	//数据库管理 API
	authParty := app.Party("/api/auth")
	{
		// 注册 API
		authParty.Post("/register", HandleRegister)
		// 登录 API
		authParty.Post("/login", HandleLogin)
		// 获取用户状态 API
		authParty.Get("/status", HandleGetUserStatus)
		// 退出登录 API
		authParty.Get("/logout", HandleLogout)
		// 修改密码 API
		authParty.Post("/password", HandleChangePassword)
	}

	// 用户管理
	app.Get("/admin/users", RequirePermission(PermissionUserRead), func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("user_manager.html")
	})
	// 用户管理 API
	userAPI := app.Party("/api/users")
	{
		// 1. 查看用户列表 - 需要 user:read 权限
		userAPI.Get("/list", RequirePermission(PermissionUserRead), HandleGetUsers)

		// 2. 创建用户 - 需要 user:create 权限
		userAPI.Post("/create", RequirePermission(PermissionUserCreate), HandleCreateUser)

		// 3. 更新用户 - 需要 user:update 权限
		userAPI.Put("/update", RequirePermission(PermissionUserUpdate), HandleUpdateUser)

		// 4. 删除用户 - 需要 user:delete 权限
		userAPI.Delete("/delete", RequirePermission(PermissionUserDelete), HandleDeleteUser)
	}

	// 角色与权限管理页面：仅限拥有 role:read 权限的用户访问
	app.Get("/admin/roles", RequirePermission(PermissionRoleRead), func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("role_manager.html")
	})
	// 角色管理 API (拆分为4个独立权限)
	roleAPI := app.Party("/api/roles")
	{
		// 1. 查看角色列表及权限详情 - 需要 role:read 权限
		roleAPI.Get("/list", RequirePermission(PermissionRoleRead), HandleGetRolesAndPermissions)

		// 2. 创建新角色 - 需要 role:create 权限
		roleAPI.Post("/create", RequirePermission(PermissionRoleCreate), HandleCreateRole)

		// 3. 更新角色权限关联 - 需要 role:update 权限
		roleAPI.Put("/permissions", RequirePermission(PermissionRoleUpdate), HandleUpdateRolePermissions)

		// 4. 删除角色 - 需要 role:delete 权限
		roleAPI.Delete("/delete/{id}", RequirePermission(PermissionRoleDelete), HandleDeleteRole)
	}

	// 文件管理页面：仅限拥有 file:read 权限的用户访问
	app.Get("/admin/files", RequirePermission(PermissionFileRead), func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("file_manager.html")
	})

	// 文件管理 API (拆分为独立权限)
	fileAPI := app.Party("/api/files")
	{
		// 1. 查看文件- 需要 file:read 权限
		fileAPI.Get("/list", RequirePermission(PermissionFileRead), HandleFileList)
		// 在 app.go 中添加新的API路由
		fileAPI.Get("/dirsize", RequirePermission(PermissionFileRead), HandleGetDirSize)

		// 2. 上传文件 - 需要 file:create 权限
		fileAPI.Post("/upload", RequirePermission(PermissionFileCreate), HandleFileUpload)

		// 3. 下载文件 - 需要 file:download 权限
		fileAPI.Get("/download", RequirePermission(PermissionFileDownload), HandleDownloadZip)

		// 4. 删除文件 - 需要 file:delete 权限
		fileAPI.Delete("/delete", RequirePermission(PermissionFileDelete), HandleFileDelete)
	}
	// 关于站长页面（固定页面，无需权限）
	app.Get("/about", func(ctx iris.Context) {
		ctx.ViewLayout(LayoutFile)
		ctx.View("about_page.html")
	})

	// 打赏作者页面（固定页面，无需权限）
	app.Get("/reward", rewardHandler)

	// 文章详情页路由：/{path}
	app.Get("/{f:path}", RequirePermission(PermissionArticleRead), articleHandler)

	// 公共静态文件路由
	// 注意：serveFileHandler 通常不需要权限控制，或者需要确保它不会拦截到文章路径
	publicDir := markdown.PublicDir
	if publicDir == "" {
		publicDir = "public"
	}
	// 建议：如果 publicDir 下的文件是公开的（如图片、CSS），则不应加权限中间件
	app.Get(fmt.Sprintf("/%s/{f:path}", publicDir), serveFileHandler)

	// 8. 启动服务器
	addr := ":" + strconv.Itoa(cfg.Server.Port)
	logger.Logger.Info("Starting server", "address", addr)

	if err := app.Run(iris.Addr(addr)); err != nil {
		logger.Logger.Error("Server run failed", "error", err)
		return err
	}

	return nil
}
