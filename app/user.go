package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"
	"strings"
	"time"

	"github.com/kataras/iris/v12"
	"go.etcd.io/bbolt"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func (u *User) HasRole(requiredRole string) bool {
	return u.Role == requiredRole
}

// HashPassword 对密码进行哈希处理
// 参数：
//   - password: 明文密码
// 返回：bcrypt哈希后的密码字符串和错误信息
// 安全特性：
//   1. 使用 bcrypt 算法，防止彩虹表攻击
//   2. 使用 DefaultCost (10)，平衡安全性和性能
//   3. 自动添加盐值（salt），每次哈希结果不同
func HashPassword(password string) (string, error) {
	// 密码长度预检查（虽然调用方也应检查，但这里作为最后一道防线）
	if len(password) < 6 {
		return "", fmt.Errorf("password too short")
	}
	
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(bytes), nil
}

// CheckPassword 验证密码
// 参数：
//   - password: 用户输入的明文密码
//   - hash: 数据库中存储的bcrypt哈希值
// 返回：密码是否匹配
// 安全特性：
//   1. 使用恒定时间比较，防止时序攻击
//   2. 自动处理哈希版本兼容性
func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// sanitizeUsername 清理和校验用户名
// 参数：
//   - username: 用户输入的用户名
// 返回：清理后的用户名和错误信息
// 安全特性：
//   1. 去除前后空格
//   2. 限制长度（3-50字符）
//   3. 仅允许字母、数字、下划线、连字符
//   4. 防止SQL注入和XSS攻击（虽然BoltDB不受SQL注入影响，但保持良好习惯）
func sanitizeUsername(username string) (string, error) {
	// 去除前后空格
	username = strings.TrimSpace(username)
	
	// 长度校验
	if len(username) < 3 {
		return "", fmt.Errorf("username must be at least 3 characters")
	}
	if len(username) > 50 {
		return "", fmt.Errorf("username must be less than 50 characters")
	}
	
	// 字符白名单校验：仅允许字母、数字、下划线、连字符
	for _, char := range username {
		if !((char >= 'a' && char <= 'z') || 
		     (char >= 'A' && char <= 'Z') || 
		     (char >= '0' && char <= '9') || 
		     char == '_' || char == '-') {
			return "", fmt.Errorf("username can only contain letters, numbers, underscores, and hyphens")
		}
	}
	
	return username, nil
}

// CreateUser 创建新用户
// 参数：
//   - username: 用户名（将自动进行sanitize处理）
//   - password: 明文密码
//   - role: 角色ID
// 返回：错误信息
// 安全特性：
//   1. 用户名白名单校验
//   2. 密码哈希存储
//   3. 防止重复创建
func CreateUser(username, password, role string) error {
	// 清理和校验用户名
	cleanUsername, err := sanitizeUsername(username)
	if err != nil {
		return err
	}
	
	// 哈希密码
	hashedPwd, err := HashPassword(password)
	if err != nil {
		return err
	}

	user := User{
		Username:  cleanUsername,
		Password:  hashedPwd,
		Role:      role,
		CreatedAt: time.Now(),
	}

	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		if b.Get([]byte(cleanUsername)) != nil {
			return fmt.Errorf("user already exists")
		}

		data, err := json.Marshal(user)
		if err != nil {
			return err
		}
		return b.Put([]byte(cleanUsername), data)
	})
}

// GetUser 获取用户信息
func GetUser(username string) (*User, error) {
	var user User
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("user not found")
		}
		return json.Unmarshal(data, &user)
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetAllUsers 获取所有用户列表 (排除密码)
// 性能优化：
//   1. 先统计用户数量，预分配切片容量，避免多次内存重新分配
//   2. 清除密码字段，防止敏感信息泄露
func GetAllUsers() ([]User, error) {
	var users []User
	
	// 第一次遍历：统计用户数量
	count := 0
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			count++
			return nil
		})
	})
	if err != nil {
		return nil, err
	}

	// 预分配切片容量，避免动态扩容
	users = make([]User, 0, count)

	// 第二次遍历：解析用户数据
	err = db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var u User
			if err := json.Unmarshal(v, &u); err != nil {
				logger.Logger.Warn("Failed to unmarshal user", "key", string(k), "error", err)
				return nil // 跳过错误数据，继续处理
			}
			u.Password = "" // 清除密码，防止敏感信息泄露
			users = append(users, u)
			return nil
		})
	})
	
	return users, err
}

// UpdateUserRole 修改用户角色
// 参数：
//   - username: 用户名
//   - newRole: 新角色ID
// 返回：错误信息，如果用户不存在或更新失败则返回错误
func UpdateUserRole(username, newRole string) error {
	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("user not found")
		}

		var u User
		// 【修复】检查 Unmarshal 返回值，防止因数据损坏导致静默失败
		if err := json.Unmarshal(data, &u); err != nil {
			return fmt.Errorf("failed to unmarshal user data: %w", err)
		}
		u.Role = newRole

		newData, err := json.Marshal(u)
		if err != nil {
			return err
		}
		return b.Put([]byte(username), newData)
	})
}

// ResetUserPassword 重置用户密码
// 参数：
//   - username: 用户名
//   - newPassword: 新密码（明文，函数内部会进行哈希处理）
// 返回：错误信息，如果用户不存在或更新失败则返回错误
func ResetUserPassword(username, newPassword string) error {
	hashedPwd, err := HashPassword(newPassword)
	if err != nil {
		return err
	}

	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("user not found")
		}

		var u User
		// 【修复】检查 Unmarshal 返回值，防止因数据损坏导致静默失败
		if err := json.Unmarshal(data, &u); err != nil {
			return fmt.Errorf("failed to unmarshal user data: %w", err)
		}
		u.Password = hashedPwd

		newData, err := json.Marshal(u)
		if err != nil {
			return err
		}
		return b.Put([]byte(username), newData)
	})
}

// DeleteUser 删除用户 (不能删除自己，也不能删除最后一个 SuperAdmin)
// 参数：
//   - targetUsername: 要删除的目标用户名
//   - operatorUsername: 执行删除操作的操作者用户名
// 返回：错误信息
// 安全限制：
//   1. 用户不能删除自己的账户
//   2. 系统必须保留至少一个超级管理员账户
func DeleteUser(targetUsername, operatorUsername string) error {
	// 防止用户误删自己的账户
	if targetUsername == operatorUsername {
		return fmt.Errorf("cannot delete yourself")
	}

	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))

		// 检查目标用户是否存在
		targetData := b.Get([]byte(targetUsername))
		if targetData == nil {
			return fmt.Errorf("user not found")
		}

		var targetUser User
		// 【修复】检查 Unmarshal 返回值，防止因数据损坏导致静默失败
		if err := json.Unmarshal(targetData, &targetUser); err != nil {
			return fmt.Errorf("failed to unmarshal target user data: %w", err)
		}

		// 如果目标是 SuperAdmin，检查是否还有其他 SuperAdmin
		// 这是为了确保系统始终有至少一个超级管理员可以管理
		if targetUser.Role == RoleSuperAdmin {
			count := 0
			b.ForEach(func(k, v []byte) error {
				var u User
				// 【修复】检查 Unmarshal 返回值，跳过损坏的数据
				if err := json.Unmarshal(v, &u); err != nil {
					logger.Logger.Warn("Failed to unmarshal user during super admin check", "key", string(k), "error", err)
					return nil // 跳过错误数据，继续检查其他用户
				}
				if u.Role == RoleSuperAdmin && string(k) != targetUsername {
					count++
				}
				return nil
			})
			if count == 0 {
				return fmt.Errorf("cannot delete the last super admin")
			}
		}

		return b.Delete([]byte(targetUsername))
	})
}

// HandleChangePassword 处理用户修改密码的 HTTP 请求
// 请求体格式：{"old_password": "旧密码", "new_password": "新密码"}
// 响应：JSON 格式的成功/失败消息
func HandleChangePassword(ctx iris.Context) {
	// 从 Cookie 中获取当前登录用户名
	username := ctx.GetCookie(CookieAuthUser)
	if username == "" {
		ctx.JSON(iris.Map{"success": false, "message": "未登录，请先登录"})
		return
	}

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}

	// 解析请求体 JSON
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "请求格式错误"})
		return
	}

	// 调用业务逻辑层函数执行密码修改
	err := ChangePassword(username, req.OldPassword, req.NewPassword)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": err.Error()})
		return
	}

	ctx.JSON(iris.Map{"success": true, "message": "密码修改成功"})
}

// ChangePassword 业务逻辑：验证旧密码并更新新密码
// 参数：
//   - username: 用户名
//   - oldPassword: 旧密码（用于验证）
//   - newPassword: 新密码（将替换旧密码）
// 返回：错误信息，如果验证失败或更新失败则返回错误
// 安全校验：
//   1. 验证用户是否存在
//   2. 验证旧密码是否正确
//   3. 新密码长度至少为6位
func ChangePassword(username, oldPassword, newPassword string) error {
	// 获取用户信息
	user, err := GetUser(username)
	if err != nil {
		return fmt.Errorf("用户不存在")
	}

	// 验证旧密码是否正确
	if !CheckPassword(oldPassword, user.Password) {
		return fmt.Errorf("当前密码错误")
	}

	// 校验新密码长度（最少6位）
	if len(newPassword) < 6 {
		return fmt.Errorf("新密码长度至少为6位")
	}

	// 对新密码进行哈希处理
	hashedPwd, err := HashPassword(newPassword)
	if err != nil {
		return err
	}

	// 更新数据库中的密码
	err = db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketUsers))
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("用户不存在")
		}

		var u User
		if err := json.Unmarshal(data, &u); err != nil {
			return err
		}

		u.Password = hashedPwd

		newData, err := json.Marshal(u)
		if err != nil {
			return err
		}

		return b.Put([]byte(username), newData)
	})

	if err != nil {
		return err
	}

	return nil
}

// DeleteAllUserSessions 删除指定用户的所有活跃Session
// 用途：当用户密码被修改或账户被禁用时，强制所有设备下线
// 参数：
//   - username: 要清除会话的用户名
// 实现逻辑：
//   1. 遍历内存中的所有 Session，找到属于该用户的 Token
//   2. 从内存中删除这些 Session
//   3. 异步从数据库中删除这些 Session（避免阻塞主线程）
func DeleteAllUserSessions(username string) {
	sessionStore.mu.Lock()
	defer sessionStore.mu.Unlock()

	// 收集需要删除的 Token
	var tokensToDelete []string
	for token, sess := range sessionStore.sessions {
		if sess.Username == username {
			tokensToDelete = append(tokensToDelete, token)
		}
	}

	// 从内存中删除
	for _, token := range tokensToDelete {
		delete(sessionStore.sessions, token)
	}

	// 批量删除数据库中的session
	// 使用 goroutine 异步执行，避免阻塞当前请求
	if len(tokensToDelete) > 0 && db != nil {
		go func(tokens []string) {
			db.Update(func(tx *bbolt.Tx) error {
				b := tx.Bucket([]byte(BucketSessions))
				if b == nil {
					return nil
				}
				for _, token := range tokens {
					b.Delete([]byte(token))
				}
				return nil
			})
		}(tokensToDelete)

		logger.Logger.Info("Deleted all sessions for user", "username", username, "count", len(tokensToDelete))
	}
}
