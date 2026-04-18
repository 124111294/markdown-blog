package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"
	"strings"

	"github.com/kataras/iris/v12"
	"go.etcd.io/bbolt"
)

// Role 角色结构
type Role struct {
	ID          string   `json:"id"`          // 唯一标识，如 "admin", "super_admin"
	Name        string   `json:"name"`        // 显示名称
	Permissions []string `json:"permissions"` // 拥有的权限ID列表
}

const (
	RoleSuperAdmin = "super_admin" // 超级管理员：管理所有用户和系统配置
	RoleAdmin      = "admin"       // 管理员：管理文件/内容
	RoleUser       = "user"        // 普通用户：仅浏览/下载
	RoleGuest      = "guest"       // 【新增】游客：受限访问
)

// HandleCreateOrUpdateRole 创建或更新角色（已废弃）
// 注意：此函数已被拆分为 HandleCreateRole 和 HandleUpdateRolePermissions 两个独立函数
// 为了保持向后兼容性暂时保留，建议后续移除
func HandleCreateOrUpdateRole(ctx iris.Context) {
	var req Role // 假设 Role 结构体已定义

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "无效请求"})
		return
	}

	// 基本校验
	if req.ID == "" || req.Name == "" {
		ctx.JSON(iris.Map{"success": false, "message": "角色ID和名称不能为空"})
		return
	}

	err := db.Update(func(tx *bbolt.Tx) error {
		bucket, err := tx.CreateBucketIfNotExists([]byte(BucketRoles))
		if err != nil {
			return err
		}

		data, err := json.Marshal(req)
		if err != nil {
			return err
		}

		return bucket.Put([]byte(req.ID), data)
	})

	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "保存角色失败: " + err.Error()})
		return
	}

	// 【核心优化】角色数据变更，立即刷新内存缓存
	if refreshErr := RefreshPermissionCache(); refreshErr != nil {
		// 记录日志，但不一定返回错误给前端，因为数据已持久化
		logger.Logger.Error("Failed to refresh permission cache after role update", "error", refreshErr)
	}

	ctx.JSON(iris.Map{"success": true, "message": "角色保存成功"})
}

// HandleCreateRole 创建新角色
// 请求体格式：{"id": "角色ID", "name": "角色名称", "permissions": ["权限ID列表"]}
// 响应：JSON 格式的成功/失败消息
// 注意：创建成功后会自动刷新权限缓存
func HandleCreateRole(ctx iris.Context) {
	var req struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Permissions []string `json:"permissions"`
	}

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "Invalid request format"})
		return
	}

	// 校验必填字段
	if req.ID == "" || req.Name == "" {
		ctx.JSON(iris.Map{"success": false, "message": "角色ID和名称不能为空"})
		return
	}

	err := CreateRole(req.ID, req.Name, req.Permissions)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}
	// 【新增】刷新缓存，确保内存中的数据与数据库同步
	RefreshPermissionCache()

	ctx.JSON(iris.Map{"success": true, "message": "角色创建成功"})
}

// CreateRole 创建新角色 (可选功能)
// 参数：
//   - id: 角色唯一标识符（如 "editor", "viewer"）
//   - name: 角色显示名称（如 "编辑者", "查看者"）
//   - permissions: 权限ID列表（如 ["file:read", "article:read"]）
// 返回：错误信息，如果角色已存在则返回错误
func CreateRole(id, name string, permissions []string) error {
	return db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists([]byte(BucketRoles))
		if err != nil {
			return err
		}
		// 检查角色是否已存在，防止重复创建
		if b.Get([]byte(id)) != nil {
			return fmt.Errorf("role already exists")
		}
		r := Role{ID: id, Name: name, Permissions: permissions}
		data, _ := json.Marshal(r)
		return b.Put([]byte(id), data)
	})
}

// HandleDeleteRole 删除角色（HTTP Handler）
// 从路径参数获取角色ID（路由定义为 /delete/{id}）
// 安全限制：
//   1. 禁止删除系统内置角色（super_admin, admin, user, guest）
//   2. 如果有用户正在使用该角色，则不允许删除
func HandleDeleteRole(ctx iris.Context) {
	// 从路径参数获取角色ID（路由定义为 /delete/{id}）
	roleID := ctx.Params().Get("id")
	
	if roleID == "" {
		ctx.JSON(iris.Map{"success": false, "message": "角色ID不能为空"})
		return
	}

	// 调用业务逻辑层函数
	err := DeleteRole(roleID)
	if err != nil {
		// 根据错误类型返回不同的HTTP状态码和消息
		switch {
		case strings.Contains(err.Error(), "不能删除"):
			ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		case strings.Contains(err.Error(), "正被"):
			ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		default:
			ctx.JSON(iris.Map{"success": false, "message": "删除角色失败: " + err.Error()})
		}
		return
	}

	// 刷新权限缓存，确保内存中的数据与数据库同步
	if refreshErr := RefreshPermissionCache(); refreshErr != nil {
		logger.Logger.Error("Failed to refresh permission cache after role delete", "error", refreshErr)
	}

	ctx.JSON(iris.Map{"success": true, "message": "角色删除成功"})
}

// GetUsersByRole 获取指定角色的所有用户
// 参数：
//   - roleID: 角色ID
// 返回：用户列表（密码字段已清空）和错误信息
// 用途：在删除角色前检查是否有用户正在使用该角色
func GetUsersByRole(roleID string) ([]User, error) {
	var users []User
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		if b == nil {
			return fmt.Errorf("users bucket not found")
		}
		return b.ForEach(func(k, v []byte) error {
			var u User
			if err := json.Unmarshal(v, &u); err != nil {
				return err
			}
			// 筛选出角色匹配的用户
			if u.Role == roleID {
				u.Password = "" // 清除密码，避免泄露
				users = append(users, u)
			}
			return nil
		})
	})
	return users, err
}

// DeleteRole 删除角色（业务逻辑层）
// 参数：
//   - roleID: 要删除的角色ID
// 返回：错误信息
// 安全限制：
//   1. 禁止删除系统内置的关键角色（super_admin, admin, user, guest）
//   2. 如果有用户正在使用该角色，则不允许删除，需先转移用户到其他角色
func DeleteRole(roleID string) error {
	// 保护机制：禁止删除系统内置的关键角色
	if roleID == RoleSuperAdmin || roleID == RoleAdmin || roleID == RoleUser || roleID == RoleGuest {
		return fmt.Errorf("不能删除系统内置角色")
	}

	// 检查是否有用户正在使用该角色
	usersWithRole, err := GetUsersByRole(roleID)
	if err != nil {
		return fmt.Errorf("检查角色使用情况失败: %w", err)
	}

	if len(usersWithRole) > 0 {
		return fmt.Errorf("该角色正被 %d 个用户使用，无法删除。请先将这些用户分配到其他角色。", len(usersWithRole))
	}

	// 执行删除操作
	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketRoles))
		if b == nil {
			return fmt.Errorf("roles bucket not found")
		}

		// 检查角色是否存在
		if b.Get([]byte(roleID)) == nil {
			return fmt.Errorf("role not found")
		}

		return b.Delete([]byte(roleID))
	})
}

// HandleGetRolesAndPermissions 获取所有角色和所有权限，用于前端渲染
func HandleGetRolesAndPermissions(ctx iris.Context) {
	roles, err := GetAllRoles()
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	perms, err := GetAllPermissions()
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	ctx.JSON(iris.Map{
		"success": true,
		"data": iris.Map{
			"roles":       roles,
			"permissions": perms,
		},
	})
}

// HandleUpdateRolePermissions 更新指定角色的权限
func HandleUpdateRolePermissions(ctx iris.Context) {
	var req struct {
		RoleID        string   `json:"role_id"`
		PermissionIDs []string `json:"permission_ids"`
	}

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "Invalid request format"})
		return
	}

	if req.RoleID == "" {
		ctx.JSON(iris.Map{"success": false, "message": "Role ID is required"})
		return
	}

	err := UpdateRolePermissions(req.RoleID, req.PermissionIDs)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	// 【新增】更新成功后刷新缓存
	if err := RefreshPermissionCache(); err != nil {
		logger.Logger.Error("Failed to refresh permission cache after update", "error", err)
		ctx.JSON(iris.Map{"success": false, "message": "Permissions updated but cache refresh failed"})
		return
	}

	ctx.JSON(iris.Map{"success": true, "message": "Role permissions updated"})
}

// UpdateRolePermissions 更新角色的权限列表
func UpdateRolePermissions(roleID string, permissionIDs []string) error {
	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketRoles))
		if b == nil {
			return fmt.Errorf("roles bucket not found")
		}

		data := b.Get([]byte(roleID))
		if data == nil {
			return fmt.Errorf("role not found: %s", roleID)
		}

		var r Role
		if err := json.Unmarshal(data, &r); err != nil {
			return err
		}

		r.Permissions = permissionIDs

		newData, err := json.Marshal(r)
		if err != nil {
			return err
		}

		return b.Put([]byte(roleID), newData)
	})
}
