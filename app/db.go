package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"
	"markdown-blog/servers"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/bbolt"
)

// 数据库相关常量
const (
	BucketSystems     = "systems"
	BucketUsers       = "users"
	BucketRoles       = "roles"
	BucketPermissions = "permissions"
)

var db *bbolt.DB

// InitDB 初始化 BoltDB 数据库
// 参数：
//   - cfg: 服务器配置，包含数据库路径和超级管理员账户信息
//
// 返回：错误信息
// 功能：
//  1. 创建数据库目录（如果不存在）
//  2. 打开或创建 BoltDB 数据库文件
//  3. 创建必要的 Bucket（systems, users, roles, permissions）
//  4. 初始化默认系统配置
//  5. 初始化默认权限定义
//  6. 初始化默认角色（super_admin, admin, user, guest）及其权限关联
//  7. 如果没有任何用户，创建默认的超级管理员账户
func InitDB(cfg *servers.Config) error {
	var (
		superAdminUsername = cfg.SuperAdminUsername
		superAdminPassword = cfg.SuperAdminPassword
		dbPath             = cfg.DbPath
	)

	// 确保数据库目录存在
	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}

	// 打开或创建 BoltDB 数据库
	// 【稳定性增强】设置合理的超时和选项
	var err error
	db, err = bbolt.Open(dbPath, 0600, &bbolt.Options{
		Timeout:      5 * time.Second,         // 获取锁的超时时间（从1秒增加到5秒，应对高并发）
		NoGrowSync:   false,                   // 确保数据同步到磁盘
		FreelistType: bbolt.FreelistArrayType, // 使用数组型空闲列表，性能更好
	})
	if err != nil {
		return fmt.Errorf("failed to open db: %w", err)
	}

	// 在事务中初始化数据库结构和默认数据
	err = db.Update(func(tx *bbolt.Tx) error {
		// 创建所有必要的 Bucket
		systemsBucket, err := tx.CreateBucketIfNotExists([]byte(BucketSystems))
		if err != nil {
			return err
		}

		usersBucket, err := tx.CreateBucketIfNotExists([]byte(BucketUsers))
		if err != nil {
			return err
		}

		rolesBucket, err := tx.CreateBucketIfNotExists([]byte(BucketRoles))
		if err != nil {
			return err
		}

		permsBucket, err := tx.CreateBucketIfNotExists([]byte(BucketPermissions))
		if err != nil {
			return err
		}

		// 初始化默认系统配置
		systemsBucket.Put([]byte(DisableRegister), []byte("false"))
		systemsBucket.Put([]byte(DisableRoles), []byte("[]"))
		systemsBucket.Put([]byte(DefaultRoleRegister), []byte(RoleUser))
		systemsBucket.Put([]byte(DefaultRoleAdmin), []byte(RoleAdmin))

		// 初始化默认权限定义
		defaultPermissions := []Permission{
			{ID: PermissionSystemConfig, Name: "系统配置", Description: "允许修改系统配置"},

			{ID: PermissionDataExport, Name: "数据导出", Description: "允许导出数据库中的数据到 Excel"},
			{ID: PermissionDataImport, Name: "数据导入", Description: "允许从 Excel 导入数据到数据库"},

			{ID: PermissionArticleRead, Name: "阅读文章", Description: "允许查看文章内容"},

			{ID: PermissionFileRead, Name: "查看文件", Description: "允许查看"},
			{ID: PermissionFileCreate, Name: "上传文件", Description: "允许上传新文件"},
			{ID: PermissionFileDownload, Name: "下载文件", Description: "允许下载文件"},
			{ID: PermissionFileDelete, Name: "删除文件", Description: "允许删除文件"},

			{ID: PermissionUserRead, Name: "查看用户", Description: "允许查看用户列表"},
			{ID: PermissionUserCreate, Name: "创建用户", Description: "允许创建新用户"},
			{ID: PermissionUserUpdate, Name: "更新用户", Description: "允许修改用户信息"},
			{ID: PermissionUserDelete, Name: "删除用户", Description: "允许删除用户"},

			{ID: PermissionRoleRead, Name: "查看角色", Description: "允许查看角色及权限配置"},
			{ID: PermissionRoleCreate, Name: "创建角色", Description: "允许创建新角色"},
			{ID: PermissionRoleUpdate, Name: "更新角色", Description: "允许修改角色权限关联"},
			{ID: PermissionRoleDelete, Name: "删除角色", Description: "允许删除角色"},
		}

		// 将权限定义写入数据库（如果不存在）
		for _, p := range defaultPermissions {
			if permsBucket.Get([]byte(p.ID)) == nil {
				data, _ := json.Marshal(p)
				permsBucket.Put([]byte(p.ID), data)
			}
		}

		// 初始化超级管理员角色（拥有所有权限）
		superAdminPerms := []string{
			PermissionSystemConfig,
			PermissionDataExport, PermissionDataImport,
			PermissionArticleRead,
			PermissionFileRead, PermissionFileCreate, PermissionFileDownload, PermissionFileDelete,
			PermissionUserRead, PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete,
			PermissionRoleRead, PermissionRoleCreate, PermissionRoleUpdate, PermissionRoleDelete,
		}
		superAdminRole := Role{
			ID:          RoleSuperAdmin,
			Name:        "超级管理员",
			Permissions: superAdminPerms,
		}
		if rolesBucket.Get([]byte(RoleSuperAdmin)) == nil {
			data, _ := json.Marshal(superAdminRole)
			rolesBucket.Put([]byte(RoleSuperAdmin), data)
		}

		// 初始化管理员角色
		adminPerms := []string{
			PermissionArticleRead,
			PermissionFileRead, PermissionFileCreate, PermissionFileDownload, PermissionFileDelete,
			PermissionUserRead, PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete,
		}
		adminRole := Role{
			ID:          RoleAdmin,
			Name:        "管理员",
			Permissions: adminPerms,
		}
		if rolesBucket.Get([]byte(RoleAdmin)) == nil {
			data, _ := json.Marshal(adminRole)
			rolesBucket.Put([]byte(RoleAdmin), data)
		}

		// 初始化普通用户角色（仅可阅读文章）
		userPerms := []string{
			PermissionArticleRead,
		}
		userRole := Role{
			ID:          RoleUser,
			Name:        "普通用户",
			Permissions: userPerms,
		}
		if rolesBucket.Get([]byte(RoleUser)) == nil {
			data, _ := json.Marshal(userRole)
			rolesBucket.Put([]byte(RoleUser), data)
		}

		// 初始化游客角色（仅可阅读文章）
		guestPerms := []string{
			PermissionArticleRead,
		}
		guestRole := Role{
			ID:          RoleGuest,
			Name:        "游客",
			Permissions: guestPerms,
		}
		if rolesBucket.Get([]byte(RoleGuest)) == nil {
			data, _ := json.Marshal(guestRole)
			rolesBucket.Put([]byte(RoleGuest), data)
		}

		// 检查是否已有用户
		count := 0
		usersBucket.ForEach(func(k, v []byte) error {
			count++
			return nil
		})

		// 如果没有用户，创建默认的超级管理员账户
		if count == 0 {
			hashedPwdAdmin, err := HashPassword(superAdminPassword)
			if err != nil {
				return err
			}
			defaultUser := User{
				Username:  superAdminUsername,
				Password:  hashedPwdAdmin,
				Role:      RoleSuperAdmin,
				CreatedAt: time.Now(),
			}
			data, err := json.Marshal(defaultUser)
			if err != nil {
				return err
			}
			if err := usersBucket.Put([]byte(superAdminUsername), data); err != nil {
				return err
			}

			logger.Logger.Warn("⚠️  Default super admin account created!",
				"username", superAdminUsername,
				"action_required", "Please login and change the password immediately")
		}

		return nil
	})

	return err
}

// CloseDB 关闭数据库
// 注意：应在程序退出时调用，确保所有数据正确写入磁盘
// 稳定性增强：
//  1. 刷新所有待写入的数据
//  2. 清理过期的Session
//  3. 保存当前状态到持久化存储
func CloseDB() {
	if db != nil {
		// 在关闭前执行一次Session清理，减少下次启动时的负担
		CleanupExpiredSessions()

		// 关闭数据库（会自动flush）
		db.Close()
		logger.Logger.Info("Database closed successfully")
	}
}
