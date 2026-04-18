package app

import (
	"encoding/json"
	"sync"

	"github.com/kataras/iris/v12"
	"go.etcd.io/bbolt" // 假设使用 bbolt，如果是 SQL 请引入对应的驱动
	// "markdown-blog/database" // 假设你有数据库包
)

const (
	DisableRegister     = "disable:register"
	DisableRoles        = "disable:roles"
	DefaultRoleRegister = "default:role:register"
	DefaultRoleAdmin    = "default:role:admin"
)

// SystemConfig 定义系统配置结构，用于序列化/反序列化
type SystemConfig struct {

	//禁止注册
	DisableRegister bool `json:"disable_register"`
	//禁止角色列表
	DisableRoles []string `json:"disable_roles"`

	//注册时默认角色
	DefaultRoleRegister string `json:"default_role_register"`
	//管理员添加用户时默认角色
	DefaultRoleAdmin string `json:"default_role_admin"`
}

var (
	// currentSystemConfig 存储当前的系统配置快照
	currentSystemConfig SystemConfig
	// configMutex 保证并发读写安全
	configMutex sync.RWMutex
)

// LoadSystemConfigToMemory 从数据库加载配置到内存
// 功能：
//   1. 从数据库读取系统配置（禁止注册、禁止角色列表、默认角色等）
//   2. 将配置存储到全局变量 currentSystemConfig 中
//   3. 使用读写锁保护并发访问
// 调用时机：
//   - 程序启动时
//   - 更新系统配置后
// 性能优势：避免每次请求都查询数据库，提高响应速度
func LoadSystemConfigToMemory() error {
	config := SystemConfig{
		DisableRegister:     false,
		DisableRoles:        []string{},
		DefaultRoleRegister: RoleUser,
		DefaultRoleAdmin:    RoleAdmin,
	}

	err := db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(BucketSystems))
		if bucket == nil {
			return nil
		}

		// 读取禁止注册配置
		if val := bucket.Get([]byte(DisableRegister)); val != nil {
			config.DisableRegister = string(val) == "true"
		}

		// 读取禁止角色列表
		if val := bucket.Get([]byte(DisableRoles)); val != nil {
			if err := json.Unmarshal(val, &config.DisableRoles); err != nil {
				config.DisableRoles = []string{}
			}
		}

		// 读取用户注册时的默认角色
		if val := bucket.Get([]byte(DefaultRoleRegister)); val != nil {
			role := string(val)
			if role != "" {
				config.DefaultRoleRegister = role
			}
		}

		// 读取管理员创建用户时的默认角色
		if val := bucket.Get([]byte(DefaultRoleAdmin)); val != nil {
			role := string(val)
			if role != "" {
				config.DefaultRoleAdmin = role
			}
		}

		return nil
	})

	if err != nil {
		return err
	}

	// 使用写锁保护，原子更新全局配置
	configMutex.Lock()
	currentSystemConfig = config
	configMutex.Unlock()

	return nil
}

// GetSystemConfigFromMemory 快速获取内存中的配置
// 返回：系统配置对象的副本
// 性能优势：从内存读取，避免数据库查询
// 线程安全：使用读锁保护并发访问
func GetSystemConfigFromMemory() SystemConfig {
	configMutex.RLock()
	defer configMutex.RUnlock()
	return currentSystemConfig
}

// HandleGetSystemConfig 从数据库获取系统配置 (API接口)
// 响应：JSON 格式，包含系统配置和所有角色列表
// 用途：前端系统管理页面加载时获取当前配置
// 注意：此函数直接从数据库读取，确保管理员看到的是最新持久化数据
func HandleGetSystemConfig(ctx iris.Context) {
	var config SystemConfig

	// 设置默认值
	config.DisableRegister = false
	config.DisableRoles = []string{}
	config.DefaultRoleRegister = RoleUser
	config.DefaultRoleAdmin = RoleAdmin

	err := db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(BucketSystems))
		if bucket == nil {
			return nil
		}

		// 获取禁止注册配置
		if val := bucket.Get([]byte(DisableRegister)); val != nil {
			config.DisableRegister = string(val) == "true"
		}

		// 获取禁止角色列表
		if val := bucket.Get([]byte(DisableRoles)); val != nil {
			if err := json.Unmarshal(val, &config.DisableRoles); err != nil {
				// 如果解析失败，返回空列表而不是错误，避免前端崩溃
				config.DisableRoles = []string{}
			}
		}

		// 获取用户注册时的默认角色
		if val := bucket.Get([]byte(DefaultRoleRegister)); val != nil {
			role := string(val)
			if role != "" {
				config.DefaultRoleRegister = role
			}
		}

		// 获取管理员创建用户时的默认角色
		if val := bucket.Get([]byte(DefaultRoleAdmin)); val != nil {
			role := string(val)
			if role != "" {
				config.DefaultRoleAdmin = role
			}
		}
		return nil
	})

	if err != nil {
		ctx.JSON(iris.Map{
			"success": false,
			"message": "获取配置失败: " + err.Error(),
		})
		return
	}

	// 获取全部角色列表，供前端下拉框使用
	roles, err := GetAllRoles()
	if err != nil {
		ctx.JSON(iris.Map{
			"success": false,
			"message": "获取全部角色列表失败: " + err.Error(),
		})
		return
	}

	ctx.JSON(iris.Map{
		"success": true,
		"data":    config,
		"roles":   roles,
	})
}

// HandleUpdateSystemConfig 更新系统配置
// 请求体格式：{"disable_register": true/false, "disable_roles": [...], ...}
// 响应：JSON 格式的成功/失败消息
// 功能：
//   1. 校验请求参数
//   2. 过滤掉超级管理员角色（防止禁止超级管理员登录）
//   3. 校验默认角色的有效性
//   4. 将配置写入数据库
//   5. 刷新内存缓存
func HandleUpdateSystemConfig(ctx iris.Context) {
	var req SystemConfig

	// 解析请求体 JSON
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "无效的请求参数"})
		return
	}

	// 安全保护：过滤掉超级管理员角色，防止禁止超级管理员登录
	filteredRoles := make([]string, 0)
	for _, role := range req.DisableRoles {
		if role != RoleSuperAdmin {
			filteredRoles = append(filteredRoles, role)
		}
	}
	req.DisableRoles = filteredRoles

	// 获取所有有效角色，用于校验默认角色的合法性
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

	// 校验注册默认角色，如果无效则使用默认值
	if !roleMap[req.DefaultRoleRegister] {
		req.DefaultRoleRegister = RoleUser
	}

	// 校验管理员创建用户默认角色，如果无效则使用默认值
	if !roleMap[req.DefaultRoleAdmin] {
		req.DefaultRoleAdmin = RoleAdmin
	}

	// 将配置写入数据库
	err = db.Update(func(tx *bbolt.Tx) error {
		bucket, err := tx.CreateBucketIfNotExists([]byte(BucketSystems))
		if err != nil {
			return err
		}

		// 保存禁止注册配置
		disableRegStr := "false"
		if req.DisableRegister {
			disableRegStr = "true"
		}
		if err := bucket.Put([]byte(DisableRegister), []byte(disableRegStr)); err != nil {
			return err
		}

		// 保存禁止角色列表
		rolesJSON, err := json.Marshal(req.DisableRoles)
		if err != nil {
			return err
		}
		if err := bucket.Put([]byte(DisableRoles), rolesJSON); err != nil {
			return err
		}

		// 保存注册默认角色
		if err := bucket.Put([]byte(DefaultRoleRegister), []byte(req.DefaultRoleRegister)); err != nil {
			return err
		}

		// 保存管理员创建用户默认角色
		if err := bucket.Put([]byte(DefaultRoleAdmin), []byte(req.DefaultRoleAdmin)); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "保存配置失败: " + err.Error()})
		return
	}

	// 【重要】刷新内存缓存，确保后续请求使用最新配置
	LoadSystemConfigToMemory()

	ctx.JSON(iris.Map{"success": true, "message": "配置已更新"})
}
