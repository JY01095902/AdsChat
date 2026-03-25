package sse

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// ChatSession 管理每个 SSE 连接的消息历史
type ChatSession struct {
	ID           string            // 会话唯一标识
	Messages     []*schema.Message // 消息历史
	CreatedAt    time.Time         // 创建时间
	LastAccessAt time.Time         // 最后访问时间
	mu           sync.RWMutex      // 读写锁
}

const (
	// MaxMessages 限制消息历史的最大数量，避免消息历史过长导致性能问题
	MaxMessages = 500
)

// NewChatSession 创建新的会话
func NewChatSession() *ChatSession {
	now := time.Now()
	return &ChatSession{
		ID:           uuid.New().String(),
		Messages:     make([]*schema.Message, 0),
		CreatedAt:    now,
		LastAccessAt: now,
	}
}

// NewChatSessionWithID 使用指定 ID 创建会话（用于恢复会话）
func NewChatSessionWithID(id string) *ChatSession {
	now := time.Now()
	return &ChatSession{
		ID:           id,
		Messages:     make([]*schema.Message, 0),
		CreatedAt:    now,
		LastAccessAt: now,
	}
}

// AddMessage 添加消息到历史
func (cs *ChatSession) AddMessage(msg *schema.Message) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Messages = append(cs.Messages, msg)
	cs.LastAccessAt = time.Now()

	// 如果消息历史超过限制，保留最近的 MaxMessages 条消息
	if len(cs.Messages) > MaxMessages {
		// 保留 system 消息（如果有）和最近的 MaxMessages-1 条消息
		keepSystem := false
		if len(cs.Messages) > 0 && cs.Messages[0].Role == "system" {
			keepSystem = true
		}

		if keepSystem {
			// 保留 system 消息 + 最近的 MaxMessages-1 条消息
			cs.Messages = append(cs.Messages[:1], cs.Messages[len(cs.Messages)-MaxMessages+1:]...)
		} else {
			// 只保留最近的 MaxMessages 条消息
			cs.Messages = cs.Messages[len(cs.Messages)-MaxMessages:]
		}
		log.Printf("[会话管理] 消息历史超过限制，已裁剪到 %d 条消息", len(cs.Messages))
	}
}

// GetMessages 获取消息历史副本
func (cs *ChatSession) GetMessages() []*schema.Message {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	cs.LastAccessAt = time.Now()
	messages := make([]*schema.Message, len(cs.Messages))
	copy(messages, cs.Messages)
	return messages
}

// Reset 重置会话
func (cs *ChatSession) Reset() {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Messages = make([]*schema.Message, 0)
	cs.LastAccessAt = time.Now()
}

// UpdateLastAccess 更新最后访问时间
func (cs *ChatSession) UpdateLastAccess() {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.LastAccessAt = time.Now()
}

// PrintMessages 打印会话中的所有消息（具有良好的可读性）
func (cs *ChatSession) PrintMessages() {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	log.Printf("╔═══════════════════════════════════════════════════════════════════╗")
	log.Printf("║                       会话消息历史                                ║")
	log.Printf("╠═══════════════════════════════════════════════════════════════════╣")
	log.Printf("║ 会话 ID: %-56s ║", cs.ID)
	log.Printf("║ 消息总数: %-54d ║", len(cs.Messages))
	log.Printf("║ 创建时间: %-54s ║", cs.CreatedAt.Format("2006-01-02 15:04:05"))
	log.Printf("║ 最后访问: %-54s ║", cs.LastAccessAt.Format("2006-01-02 15:04:05"))
	log.Printf("╚═══════════════════════════════════════════════════════════════════╝")

	if len(cs.Messages) == 0 {
		log.Printf("(暂无消息)")
		log.Printf("═══════════════════════════════════════════════════════════════════")
		return
	}

	for i, msg := range cs.Messages {
		log.Printf("")
		log.Printf("┌─ 消息 #%d ────────────────────────────────────────────────", i+1)
		log.Printf("│ Session ID: %s", cs.ID)
		log.Printf("│ 角色: %s", msg.Role)

		// 打印内容（限制长度以保持可读性）
		content := msg.Content
		if len(content) > 200 {
			content = content[:200] + "... (已截断，总长度: " + fmt.Sprintf("%d", len(msg.Content)) + " 字符)"
		}
		content = strings.ReplaceAll(content, "\n", "\n│         ") // 缩进多行内容
		log.Printf("│ 内容: %s", content)

		// 打印 MultiContent（如果有）
		if len(msg.MultiContent) > 0 {
			log.Printf("│ 多内容块: %d 个", len(msg.MultiContent))
			for j, mc := range msg.MultiContent {
				log.Printf("│   [块 %d] 类型: %s", j+1, mc.Type)
				if mc.Text != "" {
					text := mc.Text
					if len(text) > 100 {
						text = text[:100] + "..."
					}
					log.Printf("│   [块 %d] 文本: %s", j+1, text)
				}
			}
		}

		// 打印 ToolCalls（如果有）
		if len(msg.ToolCalls) > 0 {
			log.Printf("│ 工具调用: %d 个", len(msg.ToolCalls))
			for j, tc := range msg.ToolCalls {
				log.Printf("│   [工具 %d] ID: %s", j+1, tc.ID)
				log.Printf("│   [工具 %d] 名称: %s", j+1, tc.Function.Name)
				args := tc.Function.Arguments
				if len(args) > 150 {
					args = args[:150] + "..."
				}
				log.Printf("│   [工具 %d] 参数: %s", j+1, args)
			}
		}

		// 打印 ToolCallID（如果是 tool 角色）
		if msg.Role == "tool" && msg.ToolCallID != "" {
			log.Printf("│ 工具调用 ID: %s", msg.ToolCallID)
		}

		// 打印 ToolName（如果有）
		if msg.ToolName != "" {
			log.Printf("│ 工具名称: %s", msg.ToolName)
		}

		log.Printf("└───────────────────────────────────────────────────────────")
	}

	log.Printf("")
	log.Printf("╔═══════════════════════════════════════════════════════════════════╗")
	log.Printf("║                     消息历史结束                                  ║")
	log.Printf("╚═══════════════════════════════════════════════════════════════════╝")
}

// SessionManager 会话管理器
type SessionManager struct {
	sessions        sync.Map      // 会话存储（线程安全的 map）
	maxAge          time.Duration // 会话最大存活时间（未访问）
	cleanupInterval time.Duration // 清理间隔
}

// NewSessionManager 创建会话管理器
func NewSessionManager(maxAge, cleanupInterval time.Duration) *SessionManager {
	sm := &SessionManager{
		maxAge:          maxAge,
		cleanupInterval: cleanupInterval,
	}
	go sm.startCleanup()
	return sm
}

// GetOrCreateSession 获取或创建会话
// 如果提供的 sessionID 存在，返回该会话；如果不存在，创建新会话（不重用旧的 sessionID）
func (sm *SessionManager) GetOrCreateSession(sessionID string) *ChatSession {
	if sessionID != "" {
		if value, exists := sm.sessions.Load(sessionID); exists {
			// 会话存在，恢复成功
			session := value.(*ChatSession)
			session.UpdateLastAccess()
			return session
		}
		// 如果提供了 sessionID 但不存在（可能是服务端重启），创建新会话
		// 注意：不使用旧的 sessionID，而是创建全新的会话
		// 这样前端会收到新的 session_id 并更新 localStorage
		session := NewChatSession()
		sm.sessions.Store(session.ID, session)
		return session
	}

	// 创建新会话
	session := NewChatSession()
	sm.sessions.Store(session.ID, session)
	return session
}

// GetSession 获取会话（如果不存在返回 nil）
func (sm *SessionManager) GetSession(sessionID string) *ChatSession {
	if value, exists := sm.sessions.Load(sessionID); exists {
		session := value.(*ChatSession)
		session.UpdateLastAccess()
		return session
	}
	return nil
}

// GetOrCreateSessionWithID 使用指定的 sessionID 获取或创建会话
// 如果 session 存在则返回，否则使用指定的 sessionID 创建新会话
func (sm *SessionManager) GetOrCreateSessionWithID(sessionID string) *ChatSession {
	if sessionID == "" {
		return sm.GetOrCreateSession("")
	}

	// 先尝试获取
	if value, exists := sm.sessions.Load(sessionID); exists {
		session := value.(*ChatSession)
		session.UpdateLastAccess()
		return session
	}

	// 不存在，使用指定的 sessionID 创建新会话
	session := NewChatSessionWithID(sessionID)
	sm.sessions.Store(session.ID, session)
	return session
}

// RemoveSession 移除会话
func (sm *SessionManager) RemoveSession(sessionID string) {
	sm.sessions.Delete(sessionID)
}

// GetActiveSessionCount 获取当前活跃会话数
func (sm *SessionManager) GetActiveSessionCount() int {
	count := 0
	sm.sessions.Range(func(key, value interface{}) bool {
		count++
		return true
	})
	return count
}

// GetAllSessionIDs 获取所有会话 ID（用于调试）
func (sm *SessionManager) GetAllSessionIDs() []string {
	ids := make([]string, 0)
	sm.sessions.Range(func(key, value interface{}) bool {
		ids = append(ids, key.(string))
		return true
	})
	return ids
}

// startCleanup 启动后台清理任务
func (sm *SessionManager) startCleanup() {
	ticker := time.NewTicker(sm.cleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		sm.cleanup()
	}
}

// cleanup 清理过期会话
func (sm *SessionManager) cleanup() {
	now := time.Now()
	expiredSessions := make([]string, 0)

	// 遍历所有会话，找出过期的
	sm.sessions.Range(func(key, value interface{}) bool {
		id := key.(string)
		session := value.(*ChatSession)
		if now.Sub(session.LastAccessAt) > sm.maxAge {
			expiredSessions = append(expiredSessions, id)
		}
		return true
	})

	// 删除过期会话
	for _, id := range expiredSessions {
		sm.sessions.Delete(id)
		log.Printf("清理过期会话: %s", id)
	}

	if len(expiredSessions) > 0 {
		activeCount := sm.GetActiveSessionCount()
		log.Printf("清理了 %d 个过期会话，当前活跃会话数: %d", len(expiredSessions), activeCount)
	}
}
