package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"
	"sync"

	"github.com/kataras/iris/v12"
	"go.etcd.io/bbolt"
)

// PermissionCache 内存中的权限缓存
type PermissionCache struct {
	mu    sync.RWMutex
	roles map[string]Role       // key: roleID (e.g., "admin")
	perms map[string]Permission // key: permID (e.g., "file:read")
}

var permCache = &PermissionCache{
	roles: make(map[string]Role),
	perms: make(map[string]Permission),
}

// RefreshPermissionCache 从数据库重新加载所有角色和权限到内存
// 功能：
//  1. 从数据库读取所有权限定义
//  2. 从数据库读取所有角色及其权限关联
//  3. 原子替换缓存（使用新的 map 替换旧的，避免并发问题）
//
// 调用时机：
//   - 程序启动时
//   - 角色或权限数据变更后（创建、更新、删除角色）
//   - 从 Excel 导入角色/权限数据后
func RefreshPermissionCache() error {
	permCache.mu.Lock()
	defer permCache.mu.Unlock()

	newRoles := make(map[string]Role)
	newPerms := make(map[string]Permission)

	err := db.View(func(tx *bbolt.Tx) error {
		// 1. 加载所有权限
		permBucket := tx.Bucket([]byte(BucketPermissions))
		if permBucket != nil {
			err := permBucket.ForEach(func(k, v []byte) error {
				var p Permission
				if err := json.Unmarshal(v, &p); err != nil {
					logger.Logger.Warn("Failed to unmarshal permission", "key", string(k), "error", err)
					return nil // 跳过错误数据，继续处理
				}
				newPerms[p.ID] = p
				return nil
			})
			if err != nil {
				return err
			}
		}

		// 2. 加载所有角色
		roleBucket := tx.Bucket([]byte(BucketRoles))
		if roleBucket != nil {
			err := roleBucket.ForEach(func(k, v []byte) error {
				var r Role
				if err := json.Unmarshal(v, &r); err != nil {
					logger.Logger.Warn("Failed to unmarshal role", "key", string(k), "error", err)
					return nil
				}
				newRoles[r.ID] = r
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to load permissions from DB: %w", err)
	}

	// 原子替换缓存（直接赋值，因为已经持有写锁）
	permCache.roles = newRoles
	permCache.perms = newPerms

	logger.Logger.Info("Permission cache refreshed", "roles_count", len(newRoles), "perms_count", len(newPerms))
	return nil
}

// GetRoleFromCache 从缓存获取角色
// 参数：
//   - roleID: 角色ID
//
// 返回：角色对象和是否存在标志
// 性能优势：避免每次权限检查都查询数据库
func GetRoleFromCache(roleID string) (Role, bool) {
	permCache.mu.RLock()
	defer permCache.mu.RUnlock()
	r, ok := permCache.roles[roleID]
	return r, ok
}

// RequirePermission 中间件：检查当前登录用户是否拥有指定权限
// 参数：
//   - requiredPermID: 需要的权限ID（如 "file:read", "user:create"）
//
// 返回：Iris Handler 函数
// 执行流程：
//  1. 优先检查游客角色权限（公开权限，无需登录）
//  2. 验证用户身份（登录状态）
//  3. 检查具体权限并放行
//
// 使用示例：app.Get("/admin/users", RequirePermission(PermissionUserRead), handler)
func RequirePermission(requiredPermID string) iris.Handler {
	return func(ctx iris.Context) {
		// 1. 优先检查游客角色权限 (公开权限)
		if checkPublicAccess(ctx, requiredPermID) {
			return
		}

		// 2. 验证用户身份 (登录状态)
		if !authenticateUser(ctx) {
			return
		}

		// 3. 检查具体权限并放行
		checkUserPermissionAndProceed(ctx, requiredPermID)
	}
}

// checkPublicAccess 检查是否为公开权限（游客可访问）
// 参数：
//   - ctx: Iris 上下文
//   - requiredPermID: 需要的权限ID
//
// 返回：
//   - true: 表示是公开权限，已放行，调用方应停止后续执行
//   - false: 表示需要登录验证，调用方应继续执行认证流程
func checkPublicAccess(ctx iris.Context, requiredPermID string) bool {
	guestHasPerm, err := CheckGuestPermission(requiredPermID)
	if err != nil {
		logger.Logger.Error("权限校验错误", "perm", requiredPermID, "error", err)
		ctx.StatusCode(iris.StatusInternalServerError)
		ctx.JSON(iris.Map{"success": false, "message": "权限校验错误"})
		ctx.StopExecution()
		return true // 停止后续执行
	}

	if guestHasPerm {
		ctx.Next()
		return true // 停止后续执行
	}

	return false
}

// CheckGuestPermission 专门检查游客角色是否拥有指定权限 (优化版：使用内存缓存)
// 参数：
//   - requiredPermID: 需要的权限ID
//
// 返回：是否拥有权限和错误信息
// 用途：判断某个权限是否对未登录用户开放
func CheckGuestPermission(requiredPermID string) (bool, error) {
	// 从缓存获取游客角色
	role, ok := GetRoleFromCache(RoleGuest)
	if !ok {
		logger.Logger.Warn("游客角色未找到缓存中", "role_id", RoleGuest)
		return false, nil
	}

	// 检查游客角色的权限列表中是否包含所需权限
	for _, permID := range role.Permissions {
		if permID == requiredPermID {
			return true, nil
		}
	}

	return false, nil
}

// authenticateUser 验证用户身份
// 从 Cookie 中获取用户名和 Token，校验 Session 有效性
// 如果验证成功，将 username 存入 ctx.Values() 并返回 true
// 如果验证失败，处理未授权响应并返回 false
// 安全特性：
//  1. 服务端校验 Token 有效性（防止伪造）
//  2. 双重校验：确保 Cookie 中的用户名与 Token 绑定的用户名一致（防止 Cookie 篡改）
//  3. 发现无效会话时主动清除客户端 Cookie
func authenticateUser(ctx iris.Context) bool {
	usernameCookie := ctx.GetCookie(CookieAuthUser)
	tokenCookie := ctx.GetCookie(CookieAuthToken)

	if usernameCookie == "" || tokenCookie == "" {
		logger.Logger.Warn("缺少认证 Cookie")
		handleUnauthenticated(ctx)
		return false
	}

	// 【核心修改】服务端校验 Token
	session, err := ValidateSession(tokenCookie)
	if err != nil {
		logger.Logger.Warn("Session 验证失败", "error", err)
		// Token 无效或过期，清除客户端 Cookie
		ctx.RemoveCookie(CookieAuthUser)
		ctx.RemoveCookie(CookieAuthToken)
		handleUnauthenticated(ctx)
		return false
	}

	// 双重校验：确保 Cookie 中的用户名与 Token 绑定的用户名一致
	// 防止 Cookie 篡改
	if session.Username != usernameCookie {
		logger.Logger.Warn("用户名不匹配", "session_user", session.Username, "cookie_user", usernameCookie)
		ctx.RemoveCookie(CookieAuthUser)
		ctx.RemoveCookie(CookieAuthToken)
		handleUnauthenticated(ctx)
		return false
	}

	// 将验证后的用户名存入上下文
	ctx.Values().Set("username", session.Username)

	return true
}

// checkUserPermissionAndProceed 检查已登录用户的权限
// 参数：
//   - ctx: Iris 上下文
//   - requiredPermID: 需要的权限ID
//
// 功能：
//  1. 从上下文获取用户名
//  2. 调用 CheckUserPermission 检查权限
//  3. 如果拥有权限，注入用户对象并放行；否则返回 403
func checkUserPermissionAndProceed(ctx iris.Context, requiredPermID string) {
	username := ctx.Values().GetString("username")

	// 理论上 authenticateUser 成功后这里一定有 username，但为了健壮性再次检查
	if username == "" {
		ctx.StatusCode(iris.StatusUnauthorized)
		ctx.JSON(iris.Map{"success": false, "message": "未登录"})
		ctx.StopExecution()
		return
	}

	// 核心逻辑：检查登录用户的权限
	hasPerm, err := CheckUserPermission(username, requiredPermID)
	if err != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		ctx.JSON(iris.Map{"success": false, "message": "权限校验错误"})
		ctx.StopExecution()
		return
	}

	if !hasPerm {
		ctx.StatusCode(iris.StatusForbidden)
		ctx.JSON(iris.Map{"success": false, "message": "权限不足: 需要权限 " + requiredPermID})
		ctx.StopExecution()
		return
	}

	// 可选：将用户信息再次注入上下文，方便后续业务逻辑使用
	user, _ := GetUser(username)
	ctx.Values().Set("user", user)

	// 放行到下一个处理器
	ctx.Next()
}

// CheckUserPermission 检查用户是否拥有指定权限 (优化版：使用内存缓存)
// 参数：
//   - username: 用户名
//   - requiredPermID: 需要的权限ID
//
// 返回：是否拥有权限和错误信息
// 实现逻辑：
//  1. 获取用户信息，得到用户的角色
//  2. 从内存缓存中获取该角色的权限列表（避免查询数据库）
//  3. 检查角色的权限列表中是否包含所需权限
func CheckUserPermission(username string, requiredPermID string) (bool, error) {
	// 获取用户信息
	user, err := GetUser(username)
	if err != nil {
		return false, err
	}

	// 如果用户没有分配角色，则没有任何权限
	if user.Role == "" {
		return false, nil
	}

	// 从缓存获取角色（高性能，避免每次查询数据库）
	role, ok := GetRoleFromCache(user.Role)
	if !ok {
		logger.Logger.Debug("缓存获取角色", "role_id", user.Role)
		return false, nil
	}

	// 检查角色是否包含该权限
	for _, permID := range role.Permissions {
		if permID == requiredPermID {
			return true, nil
		}
	}

	return false, nil
}
