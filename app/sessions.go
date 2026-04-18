package app

import (
	"encoding/json"
	"fmt"
	"markdown-blog/logger"
	"sync"
	"time"

	"go.etcd.io/bbolt"
)

// SessionStore 内存中的 Session 存储
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*Session // key: token, value: Session
}

// 全局 Session 存储实例
var sessionStore = &SessionStore{
	sessions: make(map[string]*Session),
}

const (
	BucketSessions = "sessions"
	SessionTimeout = 24 * time.Hour
)

type Session struct {
	Token     string    `json:"token"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// CreateSession 创建 Session (内存 + 可选持久化)
// 参数：
//   - username: 用户名
// 返回：生成的 Token 和错误信息
// 实现逻辑：
//   1. 生成随机 Token
//   2. 创建 Session 对象，设置过期时间
//   3. 存入内存（快速访问）
//   4. 持久化到数据库（防止重启丢失登录状态）
func CreateSession(username string) (string, error) {
	token, err := GenerateToken()
	if err != nil {
		return "", err
	}

	now := time.Now()
	session := &Session{
		Token:     token,
		Username:  username,
		CreatedAt: now,
		ExpiresAt: now.Add(SessionTimeout), // 默认 24 小时过期
	}

	// 1. 存入内存（使用写锁保护并发安全）
	sessionStore.mu.Lock()
	sessionStore.sessions[token] = session
	sessionStore.mu.Unlock()

	// 2. 持久化到 bbolt，防止重启丢失所有登录状态
	saveSessionToDB(session)

	return token, nil
}

// saveSessionToDB 将 Session 持久化到数据库
// 参数：
//   - session: Session 对象
// 注意：此函数在 CreateSession 中被调用，用于防止服务器重启后丢失所有登录状态
func saveSessionToDB(session *Session) {
	if db == nil {
		return
	}
	data, err := json.Marshal(session)
	if err != nil {
		return
	}
	db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists([]byte(BucketSessions))
		if err != nil {
			return err
		}
		return b.Put([]byte(session.Token), data)
	})
}

// ValidateSession 校验 Session
// 参数：
//   - token: Session Token
// 返回：Session 对象或错误
// 实现逻辑（性能优化）：
//   1. 先从内存查找（读锁，高性能）
//   2. 如果内存中没有，尝试从数据库加载（冷启动或内存清理后）
//   3. 检查 Session 是否过期
//   4. 如果从数据库加载成功，则回写到内存缓存
func ValidateSession(token string) (*Session, error) {
	// 1. 先从内存查找 (读锁，高性能)
	sessionStore.mu.RLock()
	session, exists := sessionStore.sessions[token]
	sessionStore.mu.RUnlock()

	if !exists {
		// 2. 如果内存中没有，尝试从数据库加载 (冷启动或内存清理后)
		dbSession, err := loadSessionFromDB(token)
		if err != nil {
			return nil, fmt.Errorf("invalid token")
		}

		// 检查过期
		if time.Now().After(dbSession.ExpiresAt) {
			deleteSessionFromDB(token)
			return nil, fmt.Errorf("session expired")
		}

		// 加载回内存（写锁保护）
		sessionStore.mu.Lock()
		sessionStore.sessions[token] = dbSession
		sessionStore.mu.Unlock()

		return dbSession, nil
	}

	// 3. 检查内存中的 Session 是否过期
	if time.Now().After(session.ExpiresAt) {
		// 过期则删除
		DeleteSession(token)
		return nil, fmt.Errorf("session expired")
	}

	return session, nil
}

// loadSessionFromDB 从数据库中加载 Session
// 参数：
//   - token: Session Token
// 返回：Session 对象或错误
// 注意：此函数在 ValidateSession 中被调用，用于处理内存中不存在但数据库中存在的 Session（冷启动场景）
func loadSessionFromDB(token string) (*Session, error) {
	if db == nil {
		return nil, fmt.Errorf("db not initialized")
	}
	var session Session
	err := db.View(func(tx *bbolt.Tx) error {
		// 【修复】使用常量 BucketSessions 而非硬编码字符串，保持代码一致性
		b := tx.Bucket([]byte(BucketSessions))
		if b == nil {
			return fmt.Errorf("bucket not found")
		}
		data := b.Get([]byte(token))
		if data == nil {
			return fmt.Errorf("not found")
		}
		return json.Unmarshal(data, &session)
	})
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// DeleteSession 删除 Session
// 参数：
//   - token: Session Token
// 功能：同时从内存和数据库中删除 Session
// 用途：用户退出登录或 Session 过期时调用
func DeleteSession(token string) {
	// 1. 从内存删除（写锁保护）
	sessionStore.mu.Lock()
	delete(sessionStore.sessions, token)
	sessionStore.mu.Unlock()

	// 2. 从数据库删除
	deleteSessionFromDB(token)
}

// deleteSessionFromDB 从数据库中删除 Session
// 参数：
//   - token: Session Token
// 注意：此函数现在被异步调用，需确保 db 实例在全局可用且线程安全（bbolt 支持并发读写，但写操作串行）
func deleteSessionFromDB(token string) {
	if db == nil {
		return
	}
	// bbolt 的 Update 是阻塞的，但在单独的 goroutine 中执行不会阻塞 Session 内存操作的锁
	err := db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(BucketSessions)) // 使用常量 BucketSessions
		if b == nil {
			return nil
		}
		return b.Delete([]byte(token))
	})

	if err != nil {
		// 在生产环境中，建议记录日志而不是忽略错误
		logger.Logger.Warn("Failed to delete session from DB", "token", token, "error", err)
	}
}

// CleanupExpiredSessionsTicker 启动定时清理过期 Session 的协程
// 功能：每小时执行一次 CleanupExpiredSessions，清理过期的 Session
// 注意：此函数应在程序启动时调用一次
func CleanupExpiredSessionsTicker() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			CleanupExpiredSessions()
		}
	}()
}

// sessions.go

// CleanupExpiredSessions 清理过期的 Session
// 优化点：
//   1. 分离内存清理和数据库清理，避免在持有写锁时执行耗时的 DB 操作
//   2. 使用异步 Goroutine 处理数据库删除，进一步减少主线程阻塞
//   3. 双重检查：防止在 RLock 和 Lock 之间，Token 已被其他请求刷新或手动删除
// 调用时机：由 CleanupExpiredSessionsTicker 每小时自动调用一次
func CleanupExpiredSessions() {
	now := time.Now()
	var expiredTokens []string

	// 1. 【读锁阶段】快速扫描并收集过期 Token
	sessionStore.mu.RLock()
	for token, sess := range sessionStore.sessions {
		if now.After(sess.ExpiresAt) {
			expiredTokens = append(expiredTokens, token)
		}
	}
	sessionStore.mu.RUnlock()

	if len(expiredTokens) == 0 {
		return
	}

	// 2. 【写锁阶段】仅执行内存删除，速度极快
	sessionStore.mu.Lock()
	for _, token := range expiredTokens {
		// 双重检查：防止在 RLock 和 Lock 之间，该 Token 已被其他请求刷新或手动删除
		if sess, exists := sessionStore.sessions[token]; exists && now.After(sess.ExpiresAt) {
			delete(sessionStore.sessions, token)
		}
	}
	sessionStore.mu.Unlock()

	// 优化版：批量数据库删除（异步执行，不阻塞主线程）
	go func(tokens []string) {
		if db == nil {
			return
		}
		// 单个事务中删除多个 Key，效率更高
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
	}(expiredTokens)
}
