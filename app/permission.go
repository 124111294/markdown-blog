package app

import (
	"github.com/kataras/iris/v12"
)

// Permission 权限结构体，用于定义系统中的最小权限单元
type Permission struct {
	ID          string `json:"id"`          // 唯一标识，如 "file:read", "user:delete"
	Name        string `json:"name"`        // 显示名称，如 "读取文件"
	Description string `json:"description"` // 详细描述，用于管理后台展示
}

// ============================================================================
// 权限常量定义
// 命名规范: <模块>:<操作>
// 用途：用于细粒度的访问控制，每个API路由可通过 RequirePermission 中间件进行保护
// ============================================================================

const (
	// --- 系统管理模块权限 ---
	PermissionSystemConfig = "system:config" // 系统配置（如禁止注册、默认角色等）

	// --- 数据管理模块权限 ---
	PermissionDataExport = "data:export" // 导出数据到Excel
	PermissionDataImport = "data:import" // 从Excel导入数据

	// --- 文章/内容管理模块权限 ---
	PermissionArticleRead = "article:read" // 查看文章管理后台列表及文章内容（区别于前台公开阅读）

	// --- 文件/资源管理模块权限 ---
	PermissionFileRead     = "file:read"     // 浏览文件目录结构、查看文件元数据
	PermissionFileCreate   = "file:create"   // 上传新文件、创建新文件夹
	PermissionFileDownload = "file:download" // 下载文件内容到本地
	PermissionFileDelete   = "file:delete"   // 删除文件或文件夹

	// --- 用户管理模块权限 ---
	PermissionUserRead   = "user:read"   // 读取用户列表及详细信息
	PermissionUserCreate = "user:create" // 创建新用户账户
	PermissionUserUpdate = "user:update" // 更新现有用户信息（如邮箱、角色等）
	PermissionUserDelete = "user:delete" // 删除用户账户

	// --- 角色管理模块权限 ---
	PermissionRoleRead   = "role:read"   // 查看角色列表及角色包含的权限详情
	PermissionRoleCreate = "role:create" // 创建新的角色定义
	PermissionRoleUpdate = "role:update" // 修改角色名称或调整角色关联的权限集合
	PermissionRoleDelete = "role:delete" // 删除不再使用的角色
)

// injectPermissionFlags 计算当前用户的权限状态，并注入到模板上下文中
// 该函数会同时检查"登录用户权限"和"游客公开权限"，只要满足其一即视为拥有该权限。
// 注入的变量名为 HasPermission<Module><Action> (例如: HasPermissionFileRead)，方便前端模板进行细粒度控制。
//
// 性能优化：
//   1. 使用 map 映射权限ID到布尔变量，避免大量 if-else 或 switch-case
//   2. 批量检查游客权限，减少重复代码
//   3. 一次性注入所有权限标志位到模板上下文
func injectPermissionFlags(ctx iris.Context) {
	// 1. 从上下文获取当前登录用户的权限列表
	permissions := ctx.Values().Get("CurrentPermissions")
	var permList []string
	if p, ok := permissions.([]string); ok {
		permList = p
	} else if p, ok := permissions.(string); ok {
		// 兼容处理：如果存储的是字符串格式，转换为切片
		permList = []string{p}
	}
	// 将原始权限列表也注入，供某些特殊场景使用
	ctx.ViewData("CurrentPermissions", permList)

	// 2. 初始化权限映射表（key: 权限ID, value: 是否拥有）
	permMap := make(map[string]bool)

	// 3. 标记登录用户拥有的权限
	for _, perm := range permList {
		permMap[perm] = true
	}

	// 4. 定义所有需要注入的权限ID列表
	allPermIDs := []string{
		// 系统管理
		PermissionSystemConfig,

		// 数据管理
		PermissionDataExport, PermissionDataImport,

		// 文章模块
		PermissionArticleRead,

		// 文件模块
		PermissionFileRead, PermissionFileCreate, PermissionFileDownload, PermissionFileDelete,

		// 用户模块
		PermissionUserRead, PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete,

		// 角色模块
		PermissionRoleRead, PermissionRoleCreate, PermissionRoleUpdate, PermissionRoleDelete,
	}

	// 5. 检查游客权限并合并到 permMap
	for _, permID := range allPermIDs {
		if guestHasPerm, _ := CheckGuestPermission(permID); guestHasPerm {
			permMap[permID] = true
		}
	}

	// 6. 将权限映射转换为模板友好的变量名格式
	// 例如: "file:read" -> "HasPermissionFileRead"
	permVarMap := map[string]string{
		PermissionSystemConfig: "HasPermissionSystemsConfig",

		PermissionDataExport: "HasPermissionDataExport",
		PermissionDataImport: "HasPermissionDataImport",

		PermissionArticleRead: "HasPermissionArticleRead",

		PermissionFileRead:     "HasPermissionFileRead",
		PermissionFileCreate:   "HasPermissionFileCreate",
		PermissionFileDownload: "HasPermissionFileDownload",
		PermissionFileDelete:   "HasPermissionFileDelete",

		PermissionUserRead:   "HasPermissionUserRead",
		PermissionUserCreate: "HasPermissionUserCreate",
		PermissionUserUpdate: "HasPermissionUserUpdate",
		PermissionUserDelete: "HasPermissionUserDelete",

		PermissionRoleRead:   "HasPermissionRoleRead",
		PermissionRoleCreate: "HasPermissionRoleCreate",
		PermissionRoleUpdate: "HasPermissionRoleUpdate",
		PermissionRoleDelete: "HasPermissionRoleDelete",
	}

	// 7. 批量注入到模板上下文
	for permID, varName := range permVarMap {
		ctx.ViewData(varName, permMap[permID])
	}
}
