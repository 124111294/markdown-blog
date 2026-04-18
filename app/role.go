package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"

	"go.etcd.io/bbolt"
)

// GetAllRoles 获取所有角色列表
// 性能优化：
//   1. 先统计角色数量，预分配切片容量
//   2. 避免多次内存重新分配
func GetAllRoles() ([]Role, error) {
	var roles []Role
	
	// 第一次遍历：统计角色数量
	count := 0
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketRoles))
		if b == nil {
			return fmt.Errorf("roles bucket not found")
		}
		return b.ForEach(func(k, v []byte) error {
			count++
			return nil
		})
	})
	if err != nil {
		return nil, err
	}

	// 预分配切片容量
	roles = make([]Role, 0, count)

	// 第二次遍历：解析角色数据
	err = db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketRoles))
		if b == nil {
			return fmt.Errorf("roles bucket not found")
		}
		return b.ForEach(func(k, v []byte) error {
			var role Role
			if err := json.Unmarshal(v, &role); err != nil {
				logger.Logger.Warn("Failed to unmarshal role", "key", string(k), "error", err)
				return nil // 跳过错误数据
			}
			roles = append(roles, role)
			return nil
		})
	})
	
	return roles, err
}

// GetAllPermissions 获取所有权限定义
// 性能优化：
//   1. 先统计权限数量，预分配切片容量
//   2. 避免多次内存重新分配
func GetAllPermissions() ([]Permission, error) {
	var perms []Permission
	
	// 第一次遍历：统计权限数量
	count := 0
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketPermissions))
		if b == nil {
			return fmt.Errorf("permissions bucket not found")
		}
		return b.ForEach(func(k, v []byte) error {
			count++
			return nil
		})
	})
	if err != nil {
		return nil, err
	}

	// 预分配切片容量
	perms = make([]Permission, 0, count)

	// 第二次遍历：解析权限数据
	err = db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketPermissions))
		if b == nil {
			return fmt.Errorf("permissions bucket not found")
		}
		return b.ForEach(func(k, v []byte) error {
			var p Permission
			if err := json.Unmarshal(v, &p); err != nil {
				logger.Logger.Warn("Failed to unmarshal permission", "key", string(k), "error", err)
				return nil // 跳过错误数据
			}
			perms = append(perms, p)
			return nil
		})
	})
	
	return perms, err
}

// GetUserRoles 获取用户的角色的权限列表（单角色模式下直接返回用户的角色对应的权限）
func GetUserRoles(username string) ([]Role, error) {
	user, err := GetUser(username)
	if err != nil {
		return nil, err
	}

	var roles []Role
	// 如果用户没有角色，直接返回空
	if user.Role == "" {
		return roles, nil
	}

	// 【优化】优先从缓存获取角色
	role, ok := GetRoleFromCache(user.Role)
	if ok {
		roles = append(roles, role)
		return roles, nil
	}

	// 缓存未命中，从数据库获取
	dbRole, err := getUserRoleByID(user.Role)
	if err != nil {
		logger.Logger.Warn("User role not found in DB", "username", username, "role_id", user.Role)
		return roles, nil
	}

	if dbRole != nil {
		roles = append(roles, *dbRole)
	}

	return roles, nil
}

// getUserRoleByID 根据角色ID从数据库获取角色详情 (内部辅助函数)
func getUserRoleByID(roleID string) (*Role, error) {
	if roleID == "" {
		return nil, fmt.Errorf("role ID is empty")
	}

	var r *Role
	err := db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketRoles))
		if b == nil {
			return fmt.Errorf("roles bucket not found")
		}

		data := b.Get([]byte(roleID))
		if data == nil {
			return fmt.Errorf("role not found: %s", roleID)
		}

		var role Role
		if err := json.Unmarshal(data, &role); err != nil {
			return err
		}
		r = &role
		return nil
	})

	return r, err
}
