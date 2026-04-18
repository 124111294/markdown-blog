package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"markdown-blog/logger"
	"strings"
	"sync"
	"time"

	"github.com/kataras/iris/v12"
)

const (
	CookieAuthToken = "auth_token"
	CookieAuthUser  = "auth_user"
)

// GenerateToken 生成随机 Token
// 返回：64字符的十六进制随机字符串（256位熵）
// 安全特性：
//  1. 使用 crypto/rand 而非 math/rand，确保密码学安全性
//  2. 32字节 = 256位熵，暴力破解几乎不可能
//  3. 十六进制编码，便于URL和Cookie传输
func GenerateToken() (string, error) {
	bytes := make([]byte, 32) // 32字节 = 256位
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random token: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// HandleLogin 处理登录请求
// 请求体格式：{"username": "用户名", "password": "密码"}
// 响应：JSON 格式，包含登录结果和重定向路径
// 安全特性：
//  1. 登录限流：防止暴力破解（最多5次失败尝试，锁定15分钟）
//  2. 用户名和密码验证
//  3. 检查用户角色是否被禁止登录
//  4. 创建服务端 Session 并设置 HttpOnly Cookie
//  5. 自动跳转到第一个可用文章或首页
func HandleLogin(ctx iris.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	// 解析请求体 JSON
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "无效的请求格式"})
		return
	}

	// 【安全检查】验证登录尝试次数，防止暴力破解
	allowed, lockMsg := checkLoginAttempt(req.Username)
	if !allowed {
		ctx.JSON(iris.Map{"success": false, "message": lockMsg})
		return
	}

	// 获取用户信息
	user, err := GetUser(req.Username)
	if err != nil {
		// 【重要】记录失败尝试（即使是为了安全性不区分错误类型）
		recordFailedLogin(req.Username)

		// 为了安全性，不区分"用户不存在"和"密码错误"
		ctx.JSON(iris.Map{"success": false, "message": "用户名或密码错误"})
		return
	}

	// 验证密码
	if !CheckPassword(req.Password, user.Password) {
		// 【重要】记录失败尝试
		recordFailedLogin(req.Username)

		ctx.JSON(iris.Map{"success": false, "message": "用户名或密码错误"})
		return
	}

	// 检查用户角色是否被禁止登录
	config := GetSystemConfigFromMemory()
	for _, disabledRole := range config.DisableRoles {
		if user.Role == disabledRole {
			// 注意：这里不记录为失败尝试，因为是管理员主动禁用
			ctx.JSON(iris.Map{
				"success": false,
				"message": fmt.Sprintf("当前角色 [%s] 已被禁止登录，请联系管理员", user.Role),
			})
			return
		}
	}

	// 【成功】清除登录尝试记录
	clearLoginAttempts(req.Username)

	// 【核心修改】创建服务端 Session
	token, err := CreateSession(req.Username)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "服务器内部错误"})
		return
	}

	// 设置 Cookie（有效期由 SessionTimeout 常量控制）
	maxAge := int(SessionTimeout.Seconds())

	ctx.SetCookieKV("auth_token", token,
		iris.CookieExpires(time.Duration(maxAge)*time.Second),
		iris.CookieHTTPOnly(true), // 防止 JavaScript 访问 Cookie，增强安全性
		// iris.CookieSecure(true)  // TODO: 生产环境启用HTTPS后取消注释
		// iris.CookieSameSite(iris.SameSiteStrictMode)  // TODO: Iris v12可能需要不同的API
		iris.CookiePath("/"))

	ctx.SetCookieKV("auth_user", req.Username,
		iris.CookieExpires(time.Duration(maxAge)*time.Second),
		iris.CookieHTTPOnly(true),
		// iris.CookieSecure(true)  // TODO: 生产环境启用HTTPS后取消注释
		iris.CookiePath("/"))

	// 获取第一个可用的文章路径作为重定向目标
	redirectPath := getFirstArticlePath()
	if redirectPath == "" {
		redirectPath = "/"
	} else {
		// 确保重定向路径以 / 开头
		if !strings.HasPrefix(redirectPath, "/") {
			redirectPath = "/" + redirectPath
		}
	}

	ctx.JSON(iris.Map{"success": true, "message": "登录成功", "redirect": redirectPath})
}

// HandleGetUserStatus 获取当前用户的登录状态和权限信息
// 响应：JSON 格式，包含登录状态、用户名、角色、权限列表等
// 用途：前端页面加载时检查用户登录状态，动态显示/隐藏功能按钮
// 安全特性：
//  1. 服务端校验Session有效性
//  2. 发现无效会话时主动清除客户端Cookie
//  3. 返回系统配置（如是否允许注册）
func HandleGetUserStatus(ctx iris.Context) {
	// 从 Cookie 中获取用户信息
	username := ctx.GetCookie(CookieAuthUser)
	token := ctx.GetCookie(CookieAuthToken)

	isLoggedIn := false
	role := ""
	var permissions []string

	// 验证 Session 有效性
	if username != "" && token != "" {
		session, err := ValidateSession(token)
		if err == nil && session != nil && session.Username == username {
			user, err := GetUser(username)
			if err == nil && user != nil {
				role = user.Role
				isLoggedIn = true

				// 获取用户的角色权限
				roles, err := GetUserRoles(username)
				if err == nil && len(roles) > 0 {
					permissions = roles[0].Permissions
				}
			} else {
				// 用户不存在或查询失败，清除无效Cookie
				clearInvalidAuthCookies(ctx, "user_not_found")
			}
		} else {
			// Session无效或不匹配，清除Cookie
			clearInvalidAuthCookies(ctx, "invalid_session")
		}
	}

	// 获取系统配置（如是否允许注册）
	config := GetSystemConfigFromMemory()

	ctx.JSON(iris.Map{
		"success":     true,
		"isLoggedIn":  isLoggedIn,
		"username":    username,
		"role":        role,
		"permissions": permissions,
		"useRegister": !config.DisableRegister, // 是否启用注册功能
	})
}

// HandleRegister 处理注册请求
// 请求体格式：{"username": "用户名", "password": "密码"}
// 响应：JSON 格式的成功/失败消息
// 安全特性：
//  1. 检查系统是否允许注册
//  2. 校验用户名和密码强度
//  3. 使用系统配置的默认角色
//  4. 限制输入长度，防止DoS攻击
func HandleRegister(ctx iris.Context) {
	config := GetSystemConfigFromMemory()

	// 检查系统是否禁止新用户注册
	if config.DisableRegister {
		ctx.JSON(iris.Map{
			"success": false,
			"message": "当前系统禁止新用户注册",
		})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	// 【安全性】限制请求体大小（防止大Payload DoS）
	ctx.SetMaxRequestBodySize(1024) // 1KB足够

	// 解析请求体 JSON
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "无效的请求格式"})
		return
	}

	// 【安全性】清理和校验用户名
	cleanUsername, err := sanitizeUsername(req.Username)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	// 校验密码长度和强度
	if len(req.Password) < 6 {
		ctx.JSON(iris.Map{"success": false, "message": "密码长度至少为6位"})
		return
	}
	if len(req.Password) > 128 {
		ctx.JSON(iris.Map{"success": false, "message": "密码长度不能超过128位"})
		return
	}

	// 使用系统配置的默认注册角色，如果未配置则默认为普通用户
	role := config.DefaultRoleRegister
	if role == "" {
		role = RoleUser
	}

	// 创建用户
	err = CreateUser(cleanUsername, req.Password, role)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	redirectPath := "/auth/login"
	ctx.JSON(iris.Map{"success": true, "message": "注册成功，请登录", "redirect": redirectPath})

}

// HandleLogout 处理退出登录请求
// 功能：
//  1. 从服务端删除 Session
//  2. 清除客户端 Cookie
//  3. 重定向到首页
func HandleLogout(ctx iris.Context) {
	token := ctx.GetCookie(CookieAuthToken)

	// 【核心修改】服务端删除 Session
	if token != "" {
		DeleteSession(token)
	}

	// 清除认证 Cookie（复用辅助函数）
	clearInvalidAuthCookies(ctx, "logout")

	// 重定向到首页或登录页
	ctx.Redirect("/")

}

// AuthMiddleware 身份验证中间件 (用于保护路由)
// 功能：
//  1. 从 Cookie 中获取用户名和 Token
//  2. 服务端校验 Session 有效性
//  3. 双重校验：确保 Cookie 中的用户名与 Token 绑定的用户名一致
//  4. 将验证后的用户名存入上下文，供后续 Handler 使用
//
// 注意：如果验证失败，会自动清除无效 Cookie 并重定向到登录页
func AuthMiddleware(ctx iris.Context) {
	usernameCookie := ctx.GetCookie(CookieAuthUser)
	tokenCookie := ctx.GetCookie(CookieAuthToken)

	// 检查 Cookie 是否存在
	if usernameCookie == "" || tokenCookie == "" {
		handleUnauthenticated(ctx)
		return
	}

	// 【核心修改】服务端校验 Token
	session, err := ValidateSession(tokenCookie)
	if err != nil {
		// Token 无效或过期，清除客户端 Cookie
		clearInvalidAuthCookies(ctx, "invalid_token")
		handleUnauthenticated(ctx)
		return
	}

	// 双重校验：确保 Cookie 中的用户名与 Token 绑定的用户名一致
	// 防止 Cookie 篡改（虽然 Token 随机性强，但加上这层更保险）
	if session.Username != usernameCookie {
		clearInvalidAuthCookies(ctx, "username_mismatch")
		handleUnauthenticated(ctx)
		return
	}

	// 将验证后的用户名存入上下文
	ctx.Values().Set("username", session.Username)
	ctx.Next()
}

// handleUnauthenticated 处理未授权请求的统一辅助函数
// 功能：根据请求类型返回不同的响应
//   - AJAX 请求：返回 401 状态码和 JSON 错误信息
//   - 普通请求：重定向到登录页，并保留原始路径以便登录后跳转
func handleUnauthenticated(ctx iris.Context) {
	if ctx.IsAjax() {
		ctx.StatusCode(iris.StatusUnauthorized)
		ctx.JSON(iris.Map{"success": false, "message": "未登录或会话已失效"})
		ctx.StopExecution()
		return
	}
	ctx.Redirect("/auth/login?redirect="+ctx.Path(), iris.StatusTemporaryRedirect)
	ctx.StopExecution()
}

// clearInvalidAuthCookies 清除无效的认证Cookie
// 用途：发现Session无效或用户不存在时，主动清理客户端残留的Cookie
// 参数：
//   - ctx: Iris上下文
//   - reason: 清除原因（用于日志记录）
func clearInvalidAuthCookies(ctx iris.Context, reason string) {
	ctx.RemoveCookie(CookieAuthUser)
	ctx.RemoveCookie(CookieAuthToken)
}

// rateLimiter 简单的基于IP的速率限制器
var (
	rateLimiter = struct {
		mu       sync.RWMutex
		requests map[string][]time.Time // key: IP, value: 请求时间戳列表
	}{
		requests: make(map[string][]time.Time),
	}
	maxRequestsPerMinute = 60 // 每分钟最大请求数
)

// RateLimitMiddleware 简单的速率限制中间件
// 功能：限制每个IP的请求频率，防止DDoS和滥用
// 参数：
//   - maxRequests: 每分钟最大请求数
func RateLimitMiddleware(ctx iris.Context) {
	clientIP := ctx.RemoteAddr()
	now := time.Now()

	// 清理超过1分钟的旧记录
	rateLimiter.mu.Lock()
	timestamps, exists := rateLimiter.requests[clientIP]
	if exists {
		// 过滤出最近1分钟内的请求
		var recent []time.Time
		for _, ts := range timestamps {
			if now.Sub(ts) < time.Minute {
				recent = append(recent, ts)
			}
		}
		timestamps = recent
	}

	// 检查是否超过限制
	if len(timestamps) >= maxRequestsPerMinute {
		rateLimiter.mu.Unlock()

		ctx.StatusCode(iris.StatusTooManyRequests)
		ctx.JSON(iris.Map{
			"success": false,
			"message": "请求过于频繁，请稍后再试",
		})
		ctx.StopExecution()
		return
	}

	// 记录当前请求
	rateLimiter.requests[clientIP] = append(timestamps, now)
	rateLimiter.mu.Unlock()

	ctx.Next()
}

// cleanupRateLimiterTicker 启动定时清理速率限制记录的协程
func cleanupRateLimiterTicker() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			cleanupRateLimiter()
		}
	}()
}

// cleanupRateLimiter 清理过期的速率限制记录
func cleanupRateLimiter() {
	now := time.Now()

	rateLimiter.mu.Lock()
	defer rateLimiter.mu.Unlock()

	for ip, timestamps := range rateLimiter.requests {
		var recent []time.Time
		for _, ts := range timestamps {
			if now.Sub(ts) < time.Minute {
				recent = append(recent, ts)
			}
		}

		if len(recent) == 0 {
			delete(rateLimiter.requests, ip)
		} else {
			rateLimiter.requests[ip] = recent
		}
	}
}

// loginAttempts 登录尝试计数器（内存中）
// key: username, value: {count, lastAttempt}
var (
	loginAttempts = struct {
		mu       sync.RWMutex
		attempts map[string]struct {
			count       int
			lastAttempt time.Time
		}
	}{
		attempts: make(map[string]struct {
			count       int
			lastAttempt time.Time
		}),
	}
	maxLoginAttempts     = 5                // 最大失败尝试次数
	loginLockoutDuration = 15 * time.Minute // 锁定时间
)

// checkLoginAttempt 检查登录尝试是否超过限制
// 参数：
//   - username: 用户名
//
// 返回：是否允许继续尝试和错误信息
// 安全特性：
//  1. 防止暴力破解和密码喷洒攻击
//  2. 基于用户名的限流（而非IP，因为可能有反向代理）
//  3. 自动清理过期的尝试记录
func checkLoginAttempt(username string) (bool, string) {
	now := time.Now()

	loginAttempts.mu.Lock()
	defer loginAttempts.mu.Unlock()

	attempt, exists := loginAttempts.attempts[username]

	// 如果之前有尝试记录
	if exists {
		// 检查是否在锁定期间
		if attempt.count >= maxLoginAttempts {
			timeSinceLast := now.Sub(attempt.lastAttempt)
			if timeSinceLast < loginLockoutDuration {
				remaining := loginLockoutDuration - timeSinceLast
				return false, fmt.Sprintf("账户已锁定，请 %.0f 分钟后再试", remaining.Minutes())
			}
			// 锁定时间已过，重置计数
			delete(loginAttempts.attempts, username)
			return true, ""
		}

		// 如果距离上次尝试超过1小时，重置计数（防止长期累积）
		if now.Sub(attempt.lastAttempt) > time.Hour {
			delete(loginAttempts.attempts, username)
			return true, ""
		}
	}

	return true, ""
}

// recordFailedLogin 记录失败的登录尝试
// 参数：
//   - username: 用户名
func recordFailedLogin(username string) {
	now := time.Now()

	loginAttempts.mu.Lock()
	defer loginAttempts.mu.Unlock()

	attempt, exists := loginAttempts.attempts[username]
	if !exists {
		attempt = struct {
			count       int
			lastAttempt time.Time
		}{
			count:       0,
			lastAttempt: now,
		}
	}

	attempt.count++
	attempt.lastAttempt = now
	loginAttempts.attempts[username] = attempt

	// 记录日志（仅在达到阈值时）
	if attempt.count >= maxLoginAttempts {
		logger.Logger.Warn("Login attempt limit reached",
			"username", username,
			"attempts", attempt.count)
	}
}

// clearLoginAttempts 清除登录尝试记录（登录成功后调用）
// 参数：
//   - username: 用户名
func clearLoginAttempts(username string) {
	loginAttempts.mu.Lock()
	defer loginAttempts.mu.Unlock()
	delete(loginAttempts.attempts, username)
}

// cleanupLoginAttemptsTicker 启动定时清理过期登录尝试记录的协程
// 功能：每小时清理一次超过1小时的尝试记录，防止内存泄漏
func cleanupLoginAttemptsTicker() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			cleanupLoginAttempts()
		}
	}()
}

// cleanupLoginAttempts 清理过期的登录尝试记录
func cleanupLoginAttempts() {
	now := time.Now()

	loginAttempts.mu.Lock()
	defer loginAttempts.mu.Unlock()

	for username, attempt := range loginAttempts.attempts {
		// 清理超过1小时的记录
		if now.Sub(attempt.lastAttempt) > time.Hour {
			delete(loginAttempts.attempts, username)
		}
	}
}
