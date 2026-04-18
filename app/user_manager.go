package app

import (
	"markdown-blog/logger"

	"github.com/kataras/iris/v12"
)

// HandleGetUsers 获取用户列表
func HandleGetUsers(ctx iris.Context) {
	users, err := GetAllUsers()
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	// 从上下文获取当前登录用户名（由认证中间件设置）
	currentUser := ctx.Values().GetString("username")

	ctx.JSON(iris.Map{
		"success":      true,
		"data":         users,
		"current_user": currentUser, // 返回当前登录用户名
	})
}

// HandleUpdateUser 更新用户角色或重置密码
func HandleUpdateUser(ctx iris.Context) {
	var req struct {
		Username string `json:"username"`
		Action   string `json:"action"` // "change_role" or "reset_password"
		Role     string `json:"role,omitempty"`
		Password string `json:"password,omitempty"`
	}

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "Invalid request"})
		return
	}

	operator := ctx.Values().GetString("username")

	switch req.Action {
	case "change_role":
		// 禁止修改自己的角色
		if req.Username == operator {
			ctx.JSON(iris.Map{"success": false, "message": "不能修改自己的角色"})
			return
		}

		// 从数据库获取所有有效角色进行校验，支持动态角色
		validRoles, err := GetAllRoles()
		if err != nil {
			ctx.JSON(iris.Map{"success": false, "message": "获取角色列表失败"})
			return
		}

		// 构建角色ID映射表，方便快速查找
		roleMap := make(map[string]bool)
		for _, r := range validRoles {
			roleMap[r.ID] = true
		}

		// 检查请求的角色是否在合法列表中
		if !roleMap[req.Role] {
			ctx.JSON(iris.Map{"success": false, "message": "Invalid role: " + req.Role})
			return
		}

		if err := UpdateUserRole(req.Username, req.Role); err != nil {
			ctx.JSON(iris.Map{"success": false, "message": err.Error()})
			return
		}

	case "reset_password":
		// 允许重置自己的密码，也允许管理员重置他人密码
		if len(req.Password) < 6 {
			ctx.JSON(iris.Map{"success": false, "message": "Password too short"})
			return
		}

		if err := ResetUserPassword(req.Username, req.Password); err != nil {
			ctx.JSON(iris.Map{"success": false, "message": err.Error()})
			return
		}

	default:
		ctx.JSON(iris.Map{"success": false, "message": "Unknown action"})
		return
	}

	ctx.JSON(iris.Map{"success": true, "message": "User updated"})
}

// HandleDeleteUser 删除用户
func HandleDeleteUser(ctx iris.Context) {
	var req struct {
		Username string `json:"username"`
	}
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "Invalid request"})
		return
	}

	// 获取当前登录的操作者用户名
	operator := ctx.Values().GetString("username")

	// 调用底层的 DeleteUser，它内部已经包含了“不能删除自己”和“不能删除最后一个超管”的逻辑
	if err := DeleteUser(req.Username, operator); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	ctx.JSON(iris.Map{"success": true, "message": "User deleted"})
}

// HandleCreateUser 超级管理员创建新用户
// 请求体格式：{"username": "用户名", "password": "密码", "role": "角色ID"}
// 响应：JSON格式的成功/失败消息
// 安全特性：
//   1. 校验密码长度（至少6位）
//   2. 从数据库动态获取有效角色列表
//   3. 如果角色无效或未指定，使用系统配置的默认管理员角色
func HandleCreateUser(ctx iris.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "Invalid request format"})
		return
	}

	// 基本参数校验
	if req.Username == "" || req.Password == "" {
		ctx.JSON(iris.Map{"success": false, "message": "Username and password are required"})
		return
	}

	if len(req.Password) < 6 {
		ctx.JSON(iris.Map{"success": false, "message": "Password must be at least 6 characters"})
		return
	}

	// 获取所有有效角色并构建映射表
	validRoles, err := GetAllRoles()
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "获取角色列表失败"})
		return
	}

	roleMap := make(map[string]bool)
	for _, r := range validRoles {
		roleMap[r.ID] = true
	}

	// 角色校验与降级策略
	if req.Role == "" || !roleMap[req.Role] {
		// 角色未指定或无效，使用系统配置的默认管理员角色
		config := GetSystemConfigFromMemory()
		req.Role = config.DefaultRoleAdmin
		
		// 如果配置的角色也无效，降级为普通管理员角色
		if req.Role == "" || !roleMap[req.Role] {
			req.Role = RoleAdmin
		}
		
		logger.Logger.Info("Using default admin role for new user", "username", req.Username, "role", req.Role)
	}

	// 创建用户
	err = CreateUser(req.Username, req.Password, req.Role)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	ctx.JSON(iris.Map{"success": true, "message": "User created successfully"})
}
