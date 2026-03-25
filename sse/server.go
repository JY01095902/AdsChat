package sse

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/gofiber/fiber/v3"
	"github.com/minus-ai-org/ads-chat/repos"
	"github.com/minus-ai-org/ads-chat/tools"
	"github.com/valyala/fasthttp"
)

// generateRandomString 生成指定长度的随机字符串（十六进制）
func generateRandomString(length int) string {
	bytes := make([]byte, length/2+1)
	if _, err := rand.Read(bytes); err != nil {
		// 如果随机数生成失败，使用时间戳作为后备方案
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)[:length]
}

// ImageData 图片数据
type ImageData struct {
	URL          string `json:"url"`           // 图片 URL
	ThumbnailURL string `json:"thumbnail_url"` // 缩略图 URL
	Filename     string `json:"filename"`      // 文件名
	Type         string `json:"type"`          // MIME 类型
}

// UserInputData 用户输入的表单数据
type UserInputData struct {
	Brand         string      `json:"brand,omitempty"`
	Product       string      `json:"product,omitempty"`
	SellingPoint  string      `json:"selling_point,omitempty"`
	CreativeIdea  string      `json:"creative_idea,omitempty"`
	Slogan        string      `json:"slogan,omitempty"`
	Formula       string      `json:"formula,omitempty"`
	Language      string      `json:"language,omitempty"`
	AspectRatio   string      `json:"aspect_ratio,omitempty"`
	Style         string      `json:"style,omitempty"`
	ProductImages []ImageData `json:"product_images,omitempty"` // 可选的图片列表
}

// MessageRequest 前端发送的消息格式
type MessageRequest struct {
	Type      string         `json:"type"`                 // "message" 或 "reset"
	Content   string         `json:"content"`              // 用户消息内容
	UserID    string         `json:"user_id"`              // 用户 ID
	UserInput *UserInputData `json:"user_input,omitempty"` // 可选的用户表单数据
}

// MessageResponse 发送给前端的消息格式
// Type 字段的可能值：
//   - "session_id": 发送会话 ID，用于前端保存和恢复会话（包含 SessionID 字段）
//   - "history": 历史消息，用于恢复会话时发送历史消息列表（包含 Messages 字段）
//   - "content": 流式内容消息，AI 助手的回复内容（包含 Content 字段）
//   - "tool_call": 工具调用通知，表示 AI 正在调用某个工具（包含 ToolCall 字段）
//   - "tool_result": 工具执行结果，工具执行完成后的返回结果（包含 ToolCall 和 Content 字段）
//   - "done": 完成标记，表示当前消息流已完成，用于标记消息为完成状态
//   - "error": 错误消息，表示发生了错误（包含 Error 字段）
type MessageResponse struct {
	Type      string           `json:"type"`                 // 消息类型：session_id | history | content | tool_call | tool_result | done | error
	Content   string           `json:"content"`              // 消息内容（用于 content 和 tool_result 类型）
	ToolCall  *schema.ToolCall `json:"tool_call,omitempty"`  // 工具调用信息（用于 tool_call 和 tool_result 类型）
	Error     string           `json:"error,omitempty"`      // 错误信息（用于 error 类型）
	SessionID string           `json:"session_id,omitempty"` // 会话 ID（用于 session_id 类型）
	Messages  []interface{}    `json:"messages,omitempty"`   // 历史消息列表（用于 history 类型）
}

// ChatServer 聊天服务器
type ChatServer struct {
	toolMap          map[string]tool.InvokableTool
	toolCallingModel model.BaseChatModel
	sessionManager   *SessionManager
	messageRepo      *repos.MessageRepository // 消息仓库，用于持久化消息
}

func NewChatServer() (*ChatServer, error) {
	ctx := context.Background()

	// 初始化工具
	toolList := []tool.BaseTool{
		tools.SaveUserInputTool(),
		tools.GetUserInputTool(),
		tools.DuckduckgoSearchTool(),
	}

	// 创建工具映射
	toolMap := make(map[string]tool.InvokableTool)
	for _, t := range toolList {
		info, err := t.Info(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取工具信息失败: %v", err)
		}
		if invokableTool, ok := t.(tool.InvokableTool); ok {
			toolMap[info.Name] = invokableTool
		} else {
			return nil, fmt.Errorf("工具 %s 不是 InvokableTool", info.Name)
		}
	}

	// 创建聊天模型
	chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		Model:           "gpt-5",
		APIKey:          os.Getenv("OPENAI_API_KEY"),
		ReasoningEffort: "minimal",
		ExtraFields: map[string]any{
			"verbosity": "low",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("创建聊天模型失败: %v", err)
	}

	// 获取工具信息并绑定到 ChatModel
	toolInfos := make([]*schema.ToolInfo, 0, len(toolList))
	for _, t := range toolList {
		info, err := t.Info(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取工具信息失败: %v", err)
		}
		toolInfos = append(toolInfos, info)
	}
	toolCallingModel, err := chatModel.WithTools(toolInfos)
	if err != nil {
		return nil, fmt.Errorf("绑定工具失败: %v", err)
	}

	sessionManager := NewSessionManager(30*time.Minute, 5*time.Minute) // 30分钟未访问过期，每5分钟清理一次
	log.Printf("ChatServer 初始化完成，当前活跃会话数: %d", sessionManager.GetActiveSessionCount())

	// 初始化消息仓库（如果 MongoDB 已初始化）
	var messageRepo *repos.MessageRepository
	if repos.MongoDBDatabase != nil {
		messageRepo = repos.NewMessageRepository(repos.MongoDBDatabase)
		log.Printf("[初始化] ✅ 消息仓库初始化成功，MongoDB 数据库: %s", repos.MongoDBDatabase.Name())
	} else {
		log.Printf("[初始化] ⚠️  警告: MongoDB 未初始化 (repos.MongoDBDatabase == nil)，消息将不会保存到数据库")
		log.Printf("[初始化] 诊断信息:")
		log.Printf("[初始化]   - repos.MongoDBClient: %v", repos.MongoDBClient != nil)
		log.Printf("[初始化]   - repos.MongoDBDatabase: %v", repos.MongoDBDatabase != nil)
		log.Printf("[初始化] 提示: 请确保在调用 NewChatServer() 之前已调用 repos.InitMongoDB()")
		log.Printf("[初始化] 提示: 需要设置环境变量 DOCUMENT_DB_URI 和 DOCUMENT_DB_NAME")
		log.Printf("[初始化] 提示: 检查启动日志中是否有 'MongoDB 初始化失败' 的提示")
	}

	return &ChatServer{
		toolMap:          toolMap,
		toolCallingModel: toolCallingModel,
		sessionManager:   sessionManager,
		messageRepo:      messageRepo,
	}, nil
}

// convertSchemaMessageToRepoMessage 将 schema.Message 转换为 repos.Message
func (cs *ChatServer) convertSchemaMessageToRepoMessage(
	schemaMsg *schema.Message,
	userID, sessionID, requestID string,
	requestStartedTime time.Time,
	status string,
	isFinal bool,
) *repos.Message {
	// 将 schema.Message 的 Content 转换为 ContentBlock 数组
	contentBlocks := make([]repos.ContentBlock, 0)

	if schemaMsg.Content != "" {
		// 尝试将 Content 解析为 ContentBlock 数组（AI 可能返回 JSON 格式）
		// 1. 首先尝试解析为完整的消息对象（包含 role 和 content 字段）
		var aiMessage struct {
			Role    string               `json:"role"`
			Content []repos.ContentBlock `json:"content"`
		}
		if err := json.Unmarshal([]byte(schemaMsg.Content), &aiMessage); err == nil && len(aiMessage.Content) > 0 {
			// 成功解析为完整消息对象，使用其中的 content 数组
			contentBlocks = aiMessage.Content
			log.Printf("[消息转换] 成功解析 AI 返回的完整消息对象，包含 %d 个 content blocks", len(contentBlocks))
		} else {
			// 2. 尝试直接解析为 ContentBlock 数组
			var blocks []repos.ContentBlock
			if err := json.Unmarshal([]byte(schemaMsg.Content), &blocks); err == nil && len(blocks) > 0 {
				contentBlocks = blocks
				log.Printf("[消息转换] 成功解析 AI 返回的 ContentBlock 数组，包含 %d 个 blocks", len(contentBlocks))
			} else {
				// 3. 都失败了，作为纯文本处理（保存到数据库时不修复不完整的 JSON）
				contentBlocks = append(contentBlocks, repos.ContentBlock{
					Type: "text",
					Text: schemaMsg.Content,
				})
				log.Printf("[消息转换] Content 不是 JSON 格式，作为纯文本处理")
			}
		}
	}

	// 处理 MultiContent（如果有）
	if len(schemaMsg.MultiContent) > 0 {
		for _, mc := range schemaMsg.MultiContent {
			if mc.Type == "text" && mc.Text != "" {
				contentBlocks = append(contentBlocks, repos.ContentBlock{
					Type: "text",
					Text: mc.Text,
				})
			}
			// 可以根据需要扩展其他类型（如图片等）
		}
	}

	// 注意：如果没有文本内容（例如 assistant 只有工具调用），content 将是空数组 []
	// 这是符合预期的，真实反映"没有内容"的事实

	// 确保 role 不为空，如果为空则根据上下文推断（通常是 assistant）
	role := string(schemaMsg.Role)
	if role == "" {
		log.Printf("[消息转换] 警告: schemaMsg.Role 为空，自动设置为 assistant (user_id=%s, session_id=%s, request_id=%s)", userID, sessionID, requestID)
		role = "assistant"
	}

	repoMsg := &repos.Message{
		UserID:             userID,
		SessionID:          sessionID,
		RequestID:          requestID,
		Role:               role,
		Content:            contentBlocks,
		IsFinal:            isFinal,
		RequestStartedTime: requestStartedTime,
		Status:             status,
		Model:              "gpt-5",  // 可以从配置中获取
		Provider:           "openai", // 可以从配置中获取
	}

	// 如果有 ToolCalls（assistant 角色），转换并保存
	if len(schemaMsg.ToolCalls) > 0 {
		repoToolCalls := make([]repos.ToolCall, 0, len(schemaMsg.ToolCalls))
		for _, tc := range schemaMsg.ToolCalls {
			repoToolCalls = append(repoToolCalls, repos.ToolCall{
				ID:   tc.ID,
				Type: tc.Type,
				Function: repos.ToolCallFunction{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			})
		}
		repoMsg.ToolCalls = repoToolCalls
	}

	// 如果是 tool 消息，设置 ToolCallID 和 ToolName（作为顶层字段）
	if schemaMsg.Role == "tool" {
		if schemaMsg.ToolCallID != "" {
			repoMsg.ToolCallID = schemaMsg.ToolCallID
		}
		if schemaMsg.ToolName != "" {
			repoMsg.ToolName = schemaMsg.ToolName
		}
	}

	return repoMsg
}

// convertRepoMessageToSchemaMessage 将 repos.Message 转换为 schema.Message
func (cs *ChatServer) convertRepoMessageToSchemaMessage(repoMsg *repos.Message) (*schema.Message, error) {
	// 将 ContentBlock 数组转换为 Content 字符串
	// 如果只有一个 text block，直接使用文本；否则序列化为 JSON
	var content string = " " // 空字符串调用模型时会有问题，所以这里设置一个占位符，避免某些模型库将其序列化为 null
	if len(repoMsg.Content) == 1 && repoMsg.Content[0].Type == "text" {
		content = repoMsg.Content[0].Text
	} else if len(repoMsg.Content) > 0 {
		// 序列化为 JSON 数组
		contentBytes, err := json.Marshal(repoMsg.Content)
		if err != nil {
			return nil, fmt.Errorf("序列化 content blocks 失败: %w", err)
		}
		content = string(contentBytes)
	}

	schemaMsg := &schema.Message{
		Role:    schema.RoleType(repoMsg.Role),
		Content: content,
	}

	// 转换 ToolCalls（如果有）
	if len(repoMsg.ToolCalls) > 0 {
		schemaToolCalls := make([]schema.ToolCall, 0, len(repoMsg.ToolCalls))
		for _, tc := range repoMsg.ToolCalls {
			schemaToolCalls = append(schemaToolCalls, schema.ToolCall{
				ID:   tc.ID,
				Type: tc.Type,
				Function: schema.FunctionCall{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			})
		}
		schemaMsg.ToolCalls = schemaToolCalls
	}

	// 如果是 tool 消息，设置 ToolCallID 和 ToolName
	if repoMsg.Role == "tool" {
		schemaMsg.ToolCallID = repoMsg.ToolCallID
		schemaMsg.ToolName = repoMsg.ToolName
	}

	return schemaMsg, nil
}

// convertSchemaMessageToFrontendFormat 将 schema.Message 转换为前端格式
// 用于从内存（session）发送历史消息给前端
func (cs *ChatServer) convertSchemaMessageToFrontendFormat(schemaMsg *schema.Message) map[string]interface{} {
	// 解析 Content 为 ContentBlock 数组（与 convertSchemaMessageToRepoMessage 逻辑一致）
	var contentBlocks []repos.ContentBlock

	if schemaMsg.Content != "" {
		// 尝试将 Content 解析为 ContentBlock 数组
		var aiMessage struct {
			Role    string               `json:"role"`
			Content []repos.ContentBlock `json:"content"`
		}
		if err := json.Unmarshal([]byte(schemaMsg.Content), &aiMessage); err == nil && len(aiMessage.Content) > 0 {
			contentBlocks = aiMessage.Content
		} else {
			var blocks []repos.ContentBlock
			if err := json.Unmarshal([]byte(schemaMsg.Content), &blocks); err == nil && len(blocks) > 0 {
				contentBlocks = blocks
			} else {
				// 尝试修复不完整的 JSON
				repairedJSON, repaired := TryRepairIncompleteJSON(schemaMsg.Content)
				if repaired {
					// 再次尝试解析修复后的 JSON
					if err := json.Unmarshal([]byte(repairedJSON), &aiMessage); err == nil && len(aiMessage.Content) > 0 {
						contentBlocks = aiMessage.Content
					} else if err := json.Unmarshal([]byte(repairedJSON), &blocks); err == nil && len(blocks) > 0 {
						contentBlocks = blocks
					} else {
						// 修复后仍然无法解析，检查是否是 text block 中包含 JSON
						extractedBlocks := ExtractContentBlocksFromText(repairedJSON)
						if len(extractedBlocks) > 0 {
							contentBlocks = extractedBlocks
						} else {
							// 作为纯文本处理
							contentBlocks = append(contentBlocks, repos.ContentBlock{
								Type: "text",
								Text: schemaMsg.Content,
							})
						}
					}
				} else {
					// 无法修复，检查是否是 text block 中包含 JSON
					extractedBlocks := ExtractContentBlocksFromText(schemaMsg.Content)
					if len(extractedBlocks) > 0 {
						contentBlocks = extractedBlocks
					} else {
						// 作为纯文本处理
						contentBlocks = append(contentBlocks, repos.ContentBlock{
							Type: "text",
							Text: schemaMsg.Content,
						})
					}
				}
			}
		}
	}

	// 处理 contentBlocks：如果其中有 text block 包含 JSON，尝试提取
	finalBlocks := make([]repos.ContentBlock, 0)
	for _, block := range contentBlocks {
		if block.Type == "text" && block.Text != "" {
			// 尝试从 text block 中提取 content blocks
			extractedBlocks := ExtractContentBlocksFromText(block.Text)
			// 如果返回 nil，表示无法提取；如果返回空数组，表示修复后的 JSON 是完整的消息对象但没有 content
			// 两种情况都需要处理：nil 时尝试修复，空数组时直接使用
			if extractedBlocks != nil {
				// 返回了数组（可能为空），使用提取的 blocks
				finalBlocks = append(finalBlocks, extractedBlocks...)
			} else {
				// 无法提取（返回 nil），尝试修复 text block 中的 text 字段（可能包含不完整的 JSON）
				repairedText, repaired := TryRepairIncompleteJSON(block.Text)
				if repaired {
					// 修复成功，再次尝试提取（修复后的 JSON 可能可以提取了）
					extractedBlocks = ExtractContentBlocksFromText(repairedText)
					if extractedBlocks != nil {
						// 修复后可以提取（可能为空数组），使用提取的 blocks
						finalBlocks = append(finalBlocks, extractedBlocks...)
					} else {
						// 修复后仍无法提取，使用修复后的 text
						block.Text = repairedText
						finalBlocks = append(finalBlocks, block)
					}
				} else {
					// 无法修复，保留原 text block
					finalBlocks = append(finalBlocks, block)
				}
			}
		} else {
			// 非 text block，直接保留
			finalBlocks = append(finalBlocks, block)
		}
	}
	contentBlocks = finalBlocks

	// 处理 MultiContent（如果有）
	if len(schemaMsg.MultiContent) > 0 {
		for _, mc := range schemaMsg.MultiContent {
			if mc.Type == "text" && mc.Text != "" {
				contentBlocks = append(contentBlocks, repos.ContentBlock{
					Type: "text",
					Text: mc.Text,
				})
			}
		}
	}

	// 构建前端格式
	msgData := map[string]interface{}{
		"role":    string(schemaMsg.Role),
		"content": contentBlocks, // 直接发送 ContentBlock 数组
	}

	// 转换 ToolCalls（如果有）
	if len(schemaMsg.ToolCalls) > 0 {
		toolCalls := make([]interface{}, 0, len(schemaMsg.ToolCalls))
		for _, tc := range schemaMsg.ToolCalls {
			toolCalls = append(toolCalls, map[string]interface{}{
				"id":   tc.ID,
				"type": tc.Type,
				"function": map[string]interface{}{
					"name":      tc.Function.Name,
					"arguments": tc.Function.Arguments,
				},
			})
		}
		msgData["tool_calls"] = toolCalls
	}

	// 如果是 tool 消息，添加 ToolCallID 和 ToolName
	if schemaMsg.Role == "tool" {
		if schemaMsg.ToolCallID != "" {
			msgData["tool_call_id"] = schemaMsg.ToolCallID
		}
		if schemaMsg.ToolName != "" {
			msgData["tool_name"] = schemaMsg.ToolName
		}
	}

	return msgData
}

// loadSessionHistoryFromDB 从数据库加载会话历史并恢复到 session
// 返回 schema.Message 数组（用于恢复 session）和原始的 repos.Message 数组（用于发送给前端）
// 注意：repoMessages 已经按照 request_started_time 正序排序（由 FindBySessionID 保证）
func (cs *ChatServer) loadSessionHistoryFromDB(ctx context.Context, session *ChatSession, userID string) ([]*schema.Message, []*repos.Message, error) {
	if cs.messageRepo == nil {
		log.Printf("[历史恢复] 消息仓库未初始化，跳过历史消息加载")
		return nil, nil, nil
	}

	// 从数据库查询历史消息（已按 request_started_time 正序排序）
	repoMessages, err := cs.messageRepo.FindBySessionID(ctx, session.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("查询会话历史失败: %w", err)
	}

	if len(repoMessages) == 0 {
		log.Printf("[历史恢复] 会话 %s 没有历史消息", session.ID)
		return nil, nil, nil
	}

	log.Printf("[历史恢复] 从数据库加载了 %d 条历史消息 (session_id=%s)，按 request_started_time 正序", len(repoMessages), session.ID)

	// 先清空 session（防御性编程，虽然调用此函数时 session 通常为空）
	session.Reset()

	// 转换为 schema.Message 并按顺序添加到 session
	// FindBySessionID 已按 request_started_time 正序返回，按顺序 AddMessage 即可保证 session 中的顺序
	schemaMessages := make([]*schema.Message, 0, len(repoMessages))
	for _, repoMsg := range repoMessages {
		schemaMsg, err := cs.convertRepoMessageToSchemaMessage(repoMsg)
		if err != nil {
			log.Printf("[历史恢复] 转换消息失败: %v (msg_id=%s)", err, repoMsg.ID.Hex())
			continue
		}
		schemaMessages = append(schemaMessages, schemaMsg)
		// if schemaMsg.Content != "" { // tool_call 的话是空，这样的数据如果加到 session 中再次调用 AI 时会报错
		session.AddMessage(schemaMsg)
		// }
	}

	log.Printf("[历史恢复] 成功恢复 %d 条消息到 session (session_id=%s)，保持 request_started_time 正序", len(schemaMessages), session.ID)
	return schemaMessages, repoMessages, nil
}

// createPlaceholderMessage 创建占位消息（用于流式消息）
// 返回消息 ID，用于后续更新
func (cs *ChatServer) createPlaceholderMessage(
	ctx context.Context,
	userID, sessionID, requestID string,
	requestStartedTime time.Time,
) (string, error) {
	if cs.messageRepo == nil {
		return "", fmt.Errorf("消息仓库未初始化")
	}

	// 创建空的占位消息，ID 由数据库自动生成
	placeholderMsg := &repos.Message{
		UserID:             userID,
		SessionID:          sessionID,
		RequestID:          requestID,
		Role:               "assistant",
		Content:            []repos.ContentBlock{{Type: "text", Text: ""}},
		IsFinal:            false,
		RequestStartedTime: requestStartedTime,
		Status:             "streaming",
		Model:              "gpt-5",
		Provider:           "openai",
	}

	// 同步创建占位消息，ID 由 repository 层自动生成
	msgID, err := cs.messageRepo.SaveMessage(ctx, placeholderMsg)
	if err != nil {
		log.Printf("[数据库保存] 创建占位消息失败: %v (user_id=%s, session_id=%s, request_id=%s)", err, userID, sessionID, requestID)
		return "", fmt.Errorf("创建占位消息失败: %w", err)
	}

	log.Printf("[数据库保存] 占位消息已创建: msg_id=%s, user_id=%s, session_id=%s, request_id=%s, role=assistant", msgID, userID, sessionID, requestID)
	return msgID, nil
}

// saveMessageToDB 保存消息到数据库（异步，不阻塞主流程）
// 注意：对于流式消息（assistant），应该使用 createPlaceholderMessage + completePlaceholderMessage
func (cs *ChatServer) saveMessageToDB(
	schemaMsg *schema.Message,
	userID, sessionID, requestID string,
	requestStartedTime time.Time,
	status string,
	isFinal bool,
) {
	if cs.messageRepo == nil {
		// MongoDB 未初始化，跳过保存
		log.Printf("[数据库保存] 警告: messageRepo 为 nil，消息未保存 (user_id=%s, session_id=%s, request_id=%s, role=%s). 请检查 MongoDB 连接是否已初始化", userID, sessionID, requestID, schemaMsg.Role)
		return
	}

	// 异步保存，避免阻塞主流程
	go func() {
		// 创建新的 context，避免使用可能被取消的外部 context
		saveCtx := context.Background()
		saveCtx, cancel := context.WithTimeout(saveCtx, 10*time.Second)
		defer cancel()

		repoMsg := cs.convertSchemaMessageToRepoMessage(
			schemaMsg,
			userID,
			sessionID,
			requestID,
			requestStartedTime,
			status,
			isFinal,
		)

		log.Printf("[数据库保存] 开始保存消息: user_id=%s, session_id=%s, request_id=%s, role=%s, content_blocks=%d",
			userID, sessionID, requestID, schemaMsg.Role, len(repoMsg.Content))

		msgID, err := cs.messageRepo.SaveMessage(saveCtx, repoMsg)
		if err != nil {
			log.Printf("[数据库保存] 保存消息到数据库失败: %v (user_id=%s, session_id=%s, request_id=%s, role=%s)",
				err, userID, sessionID, requestID, schemaMsg.Role)
		} else {
			log.Printf("[数据库保存] 消息已保存到数据库: msg_id=%s (user_id=%s, session_id=%s, request_id=%s, role=%s, content_blocks=%d, is_final=%v)",
				msgID, userID, sessionID, requestID, schemaMsg.Role, len(repoMsg.Content), isFinal)
		}
	}()
}

// sendMessage 发送 SSE 消息到客户端（用于在 SetBodyStreamWriter 内部调用）
func (cs *ChatServer) sendMessage(w *bufio.Writer, msg MessageResponse) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("序列化消息失败: %v", err)
	}

	// SSE 格式: data: {json}\n\n
	sseData := fmt.Sprintf("data: %s\n\n", string(data))

	// 写入数据
	_, err = w.WriteString(sseData)
	if err != nil {
		// "short write" 错误表示客户端已关闭连接，这是正常情况，不需要打印错误日志
		if strings.Contains(err.Error(), "short write") {
			return fmt.Errorf("connection closed")
		}
		return fmt.Errorf("发送 SSE 消息失败: %v", err)
	}

	// 刷新数据，确保立即发送到客户端
	if err := w.Flush(); err != nil {
		// "short write" 错误表示客户端已关闭连接，这是正常情况，不需要打印错误日志
		if strings.Contains(err.Error(), "short write") {
			return fmt.Errorf("connection closed")
		}
		return fmt.Errorf("刷新 SSE 消息失败: %v", err)
	}

	// 只有在真正发送成功后才打印日志
	// log.Printf("SSE 消息已发送: %s (类型: %s, 字节数: %d)", string(data), msg.Type, n)

	return nil
}

// initializeNewSession 初始化新会话并发送欢迎语
// w 是 SSE 流写入器，用于发送消息
// userID 用户 ID，用于保存消息到数据库
// requestID 请求 ID，用于标识一次完整的 AI 请求流程
// requestStartedTime 请求开始时间，由后端统一生成
// 注意：session_id 已经在 HandleSSE 中发送，这里不再重复发送
func (cs *ChatServer) initializeNewSession(w *bufio.Writer, session *ChatSession, userID, requestID string, requestStartedTime time.Time) error {

	// 初始化消息并让 AI 先输出内容
	messages := []*schema.Message{
		{
			Role:    "system",
			Content: getSystemPrompt(),
		},
		{
			Role:    "user",
			Content: "hello",
		},
	}
	session.AddMessage(messages[0])
	session.AddMessage(messages[1])

	// 保存 system 和初始 user 消息到数据库
	// 注意：system 消息的时间应该早于 user 消息，确保在数据库中的顺序正确
	// 由于 saveMessageToDB 是异步执行，使用不同的时间戳来保证顺序
	systemTime := requestStartedTime.Add(-100 * time.Millisecond) // system 消息时间早 0.1 秒
	cs.saveMessageToDB(messages[0], userID, session.ID, requestID, systemTime, "completed", false)
	cs.saveMessageToDB(messages[1], userID, session.ID, requestID, requestStartedTime, "completed", false)

	// 主动调用 AI（同步执行，等待完成）
	responseTime := requestStartedTime.Add(100 * time.Millisecond)
	cs.callAI(w, session, messages, userID, requestID, responseTime)
	return nil
}

// StreamResult 流式消息收集结果
type StreamResult struct {
	Message   *schema.Message // 合并后的消息
	IsAborted bool            // 是否被中断（客户端断开连接等）
}

// collectStreamMessage 从流式响应中收集完整的消息对象（包括 tool_calls）
// 同时实时发送内容到 SSE 流，实现真正的流式输出
// 返回消息和是否被中断的标志
func (cs *ChatServer) collectStreamMessage(w *bufio.Writer, sr *schema.StreamReader[*schema.Message]) *StreamResult {
	defer sr.Close()
	log.Printf("[流式输出] 开始收集流式消息")

	var messages []*schema.Message
	chunkCount := 0
	isAborted := false

	for {
		chunk, err := sr.Recv()
		if err == io.EOF {
			log.Printf("[流式输出] 流式读取完成 (EOF)，共收到 %d 个 chunks", chunkCount)
			break
		}
		if err != nil {
			// 将 ErrUnexpectedEOF 视为正常流结束，避免中断整个对话
			if errors.Is(err, io.ErrUnexpectedEOF) {
				log.Printf("[流式输出] 流式输出提前结束 (UnexpectedEOF)，共收到 %d 个 chunks: %v", chunkCount, err)
				break
			}
			log.Printf("[流式输出] 接收流式消息失败，共收到 %d 个 chunks: %v", chunkCount, err)
			isAborted = true
			break
		}
		chunkCount++

		// // JSON 格式输出 chunk
		// if chunkJSON, err := json.MarshalIndent(chunk, "", "  "); err != nil {
		// 	log.Printf("chunk JSON 序列化失败: %v", err)
		// } else {
		// 	fmt.Printf("chunk: %s\n", string(chunkJSON))
		// }
		// 实时发送内容（流式输出）
		if chunk.Content != "" {
			contentMsg := MessageResponse{
				Type:    "content",
				Content: chunk.Content,
			}
			if err := cs.sendMessage(w, contentMsg); err != nil {
				// 如果 SSE 连接已关闭（short write、broken pipe 等），立即中断流式传输
				// 这是正常情况，不需要打印错误日志
				if strings.Contains(err.Error(), "connection closed") {
					log.Printf("[流式输出] 客户端已断开连接，停止发送")
					isAborted = true
				} else {
					log.Printf("[流式输出] 发送流式内容失败: %v", err)
					isAborted = true
				}
				break
			}
		}

		// 收集所有 chunk messages
		messages = append(messages, chunk)
	}

	// 使用 schema.ConcatMessages 合并所有消息
	log.Printf("[流式输出] 开始合并消息，共 %d 个 chunks", len(messages))
	resp, err := schema.ConcatMessages(messages)
	if err != nil {
		log.Printf("[流式输出] ConcatMessages 失败: %v", err)
		// 如果合并失败，返回一个空消息，标记为中断
		return &StreamResult{
			Message: &schema.Message{
				Role:      "assistant",
				Content:   "",
				ToolCalls: []schema.ToolCall{},
			},
			IsAborted: true,
		}
	}

	// 如果合并后的消息 role 为空，设置为 assistant（流式消息都是 assistant 的回复）
	if resp.Role == "" {
		log.Printf("[流式输出] 警告: 合并后的消息 role 为空，自动设置为 assistant")
		resp.Role = "assistant"
	}

	log.Printf("[流式输出] 消息合并完成，最终内容长度: %d, tool_calls 数量: %d, role: %s, is_aborted: %v", len(resp.Content), len(resp.ToolCalls), resp.Role, isAborted)

	// 详细打印 tool_calls 信息（用于调试）
	if len(resp.ToolCalls) > 0 {
		for i, tc := range resp.ToolCalls {
			log.Printf("[流式输出] ToolCall[%d]: Name=%s, ID=%s", i, tc.Function.Name, tc.ID)
		}
	} else {
		log.Printf("[流式输出] 警告: 没有 tool_calls，检查 chunks 中是否包含 tool_calls 信息")
		// 检查 chunks 中是否有 tool_calls
		toolCallsFound := false
		for i, msg := range messages {
			if len(msg.ToolCalls) > 0 {
				toolCallsFound = true
				log.Printf("[流式输出] Chunk[%d] 包含 %d 个 tool_calls", i, len(msg.ToolCalls))
				for j, tc := range msg.ToolCalls {
					log.Printf("[流式输出]   ToolCall[%d]: Name=%s, ID=%s, Arguments=%s", j, tc.Function.Name, tc.ID, tc.Function.Arguments)
				}
			}
		}
		if !toolCallsFound {
			log.Printf("[流式输出] 所有 chunks 中都没有 tool_calls，这可能是正常的（AI 决定不需要调用工具）")
		}
	}

	return &StreamResult{
		Message:   resp,
		IsAborted: isAborted,
	}
}

// completePlaceholderMessage 完成占位消息，更新为最终状态（在 AI 输出结束后一次性更新完整内容）
// 通过消息 ID 来更新之前创建的占位消息
// isAborted 表示流式输出是否被中断
func (cs *ChatServer) completePlaceholderMessage(
	msgID string,
	userID, sessionID, requestID string,
	schemaMsg *schema.Message,
	requestStartedTime time.Time,
	isAborted bool,
) {
	if cs.messageRepo == nil {
		log.Printf("[数据库更新] 警告: messageRepo 为 nil，流式消息未更新 (msg_id=%s, user_id=%s, session_id=%s, request_id=%s, role=%s). 请检查 MongoDB 连接是否已初始化", msgID, userID, sessionID, requestID, schemaMsg.Role)
		return
	}

	if msgID == "" {
		log.Printf("[数据库更新] 警告: 消息 ID 为空，无法更新流式消息 (user_id=%s, session_id=%s, request_id=%s, role=%s)", userID, sessionID, requestID, schemaMsg.Role)
		return
	}

	// 异步更新，避免阻塞主流程
	go func() {
		// 创建新的 context，避免使用可能被取消的外部 context
		updateCtx := context.Background()
		updateCtx, cancel := context.WithTimeout(updateCtx, 10*time.Second)
		defer cancel()

		isFinal := len(schemaMsg.ToolCalls) == 0

		// 确定 status：如果流式输出被中断，设置为 "aborted"
		status := "completed"
		if isAborted {
			status = "aborted"
			log.Printf("[数据库更新] 流式输出被中断，设置 status=aborted")
		}

		repoMsg := cs.convertSchemaMessageToRepoMessage(
			schemaMsg,
			userID,
			sessionID,
			requestID,
			requestStartedTime,
			status,
			isFinal,
		)

		log.Printf("[数据库更新] 开始更新流式消息: msg_id=%s, user_id=%s, session_id=%s, request_id=%s, role=%s, content_blocks=%d, is_final=%v, status=%s, is_aborted=%v",
			msgID, userID, sessionID, requestID, schemaMsg.Role, len(repoMsg.Content), isFinal, repoMsg.Status, isAborted)

		if err := cs.messageRepo.UpdateMessageByID(updateCtx, msgID, repoMsg); err != nil {
			log.Printf("[数据库更新] ⚠️  完成流式消息失败: %v (msg_id=%s, user_id=%s, session_id=%s, request_id=%s, role=%s)", err, msgID, userID, sessionID, requestID, schemaMsg.Role)
		} else {
			log.Printf("[数据库更新] ✅ 流式消息已更新: msg_id=%s, is_final=%v, content_blocks=%d, status=%s (user_id=%s, session_id=%s, request_id=%s, role=%s, is_aborted=%v)",
				msgID, isFinal, len(repoMsg.Content), repoMsg.Status, userID, sessionID, requestID, schemaMsg.Role, isAborted)
		}
	}()
}

// logMessagesForLLM 打印传给 LLM 的消息列表，用于调试
// 注意：这是一个调试函数，可以在不需要时删除
func (cs *ChatServer) logMessagesForLLM(messages []*schema.Message, iteration int) {
	log.Printf("[AI处理] ========== 传给 LLM 的消息列表 (第 %d 次迭代, 共 %d 条) ==========", iteration+1, len(messages))
	for i, msg := range messages {
		toolCallsInfo := ""
		if len(msg.ToolCalls) > 0 {
			toolCallsInfo = fmt.Sprintf(", tool_calls: %d 个", len(msg.ToolCalls))
			for j, tc := range msg.ToolCalls {
				toolCallsInfo += fmt.Sprintf(" [%d: %s(id=%s)]", j, tc.Function.Name, tc.ID)
			}
		}
		toolInfo := ""
		if msg.Role == "tool" {
			toolInfo = fmt.Sprintf(", tool_call_id: %s, tool_name: %s", msg.ToolCallID, msg.ToolName)
		}

		// 详细输出 content 的值和类型
		contentValue := msg.Content
		contentType := fmt.Sprintf("%T", msg.Content)
		contentLen := len(contentValue)
		isEmpty := contentValue == ""
		contentPreview := contentValue
		if len(contentPreview) > 100 {
			contentPreview = contentPreview[:100] + "..."
		}

		log.Printf("[AI处理] 消息[%d]: role=%s%s%s", i, msg.Role, toolCallsInfo, toolInfo)
		log.Printf("[AI处理]    content 类型: %s, 长度: %d, 是否为空: %v", contentType, contentLen, isEmpty)
		if isEmpty {
			log.Printf("[AI处理]    ⚠️  content 为空字符串！")
		} else {
			log.Printf("[AI处理]    content 值: %s", contentPreview)
		}

		// 检查 tool 消息前面是否有对应的 assistant 消息包含 tool_calls
		if msg.Role == "tool" && i > 0 {
			prevMsg := messages[i-1]
			if prevMsg.Role != "assistant" || len(prevMsg.ToolCalls) == 0 {
				log.Printf("[AI处理] ⚠️  警告: 消息[%d] 是 tool 消息，但前一条消息[%d] role=%s, tool_calls=%d，可能不匹配", i, i-1, prevMsg.Role, len(prevMsg.ToolCalls))
			} else {
				// 检查 tool_call_id 是否匹配
				found := false
				for _, tc := range prevMsg.ToolCalls {
					if tc.ID == msg.ToolCallID {
						found = true
						break
					}
				}
				if !found {
					log.Printf("[AI处理] ⚠️  警告: 消息[%d] 的 tool_call_id=%s 在前一条消息的 tool_calls 中未找到", i, msg.ToolCallID)
				}
			}
		}
	}
	log.Printf("[AI处理] ==========================================================")
}

// callAI 调用 AI 模型并处理回复，包括工具调用和流式输出
// w 是 SSE 流写入器，用于发送消息
// userID 用户 ID，用于保存消息到数据库
// requestID 请求 ID，用于标识一次完整的 AI 请求流程
// requestStartedTime 请求开始时间，由后端统一生成，确保同一 request 的所有消息时间一致
func (cs *ChatServer) callAI(w *bufio.Writer, session *ChatSession, messages []*schema.Message, userID, requestID string, requestStartedTime time.Time) {
	log.Printf("[AI处理] 开始处理消息，会话 ID: %s, 消息数量: %d, userID: %s, requestID: %s", session.ID, len(messages), userID, requestID)
	ctx := context.WithValue(context.Background(), tools.SessionIDKey{}, session.ID)

	// 循环处理 tool calls，直到没有 tool calls 为止
	maxIterations := 10
	for iteration := 0; iteration < maxIterations; iteration++ {
		log.Printf("[AI处理] 第 %d 次迭代，调用 AI 模型", iteration+1)

		// 打印传给 LLM 的消息列表，用于调试（可以删除此函数调用）
		cs.logMessagesForLLM(messages, iteration)

		response, err := cs.toolCallingModel.Stream(ctx, messages)
		if err != nil {
			log.Printf("[AI处理] AI 模型调用失败: %v", err)
			errorMsg := MessageResponse{
				Type:  "error",
				Error: fmt.Sprintf("Generate failed: %v", err),
			}
			if sendErr := cs.sendMessage(w, errorMsg); sendErr != nil {
				log.Printf("[AI处理] 发送错误消息失败: %v", sendErr)
			}
			return
		}
		log.Printf("[AI处理] AI 模型调用成功，开始收集流式消息")

		// 在流式开始前，先创建占位消息，获取消息 ID 用于后续更新
		msgID, err := cs.createPlaceholderMessage(ctx, userID, session.ID, requestID, requestStartedTime)
		if err != nil {
			log.Printf("[AI处理] 创建占位消息失败: %v，继续流式处理但不更新数据库", err)
			msgID = "" // 如果创建失败，msgID 为空，completePlaceholderMessage 会跳过更新
		}

		// 收集完整的消息对象（包括 tool_calls），同时实时发送内容
		streamResult := cs.collectStreamMessage(w, response)
		assistantMsg := streamResult.Message
		log.Printf("[AI处理] 流式消息收集完成，内容长度: %d, tool_calls 数量: %d, is_aborted: %v", len(assistantMsg.Content), len(assistantMsg.ToolCalls), streamResult.IsAborted)

		// AI 输出结束后，通过消息 ID 完成占位消息
		cs.completePlaceholderMessage(msgID, userID, session.ID, requestID, assistantMsg, requestStartedTime, streamResult.IsAborted)

		// // 调试输出：查看 MultiContent / AssistantGenMultiContent / UserInputMultiContent
		// if debugBytes, err := json.MarshalIndent(assistantMsg, "", "  "); err != nil {
		// 	log.Printf("assistantMsg 调试输出失败: %v", err)
		// } else {
		// 	log.Printf("assistantMsg 调试输出: %s", string(debugBytes))
		// }

		// 添加助手消息到历史
		messages = append(messages, assistantMsg)
		session.AddMessage(assistantMsg)

		// 检查是否有 tool calls
		isFinal := len(assistantMsg.ToolCalls) == 0
		// 注意：消息已经在 collectStreamMessage 中通过 completePlaceholderMessage 完成
		// 这里不需要再次保存

		if isFinal {
			// 没有 tool calls，对话结束
			log.Printf("[AI处理] 没有 tool calls，发送 done 消息")
			doneMsg := MessageResponse{
				Type: "done",
			}
			if sendErr := cs.sendMessage(w, doneMsg); sendErr != nil {
				log.Printf("[AI处理] 发送 done 消息失败: %v", sendErr)
			}
			// 打印完整的会话消息历史
			// session.PrintMessages()
			break
		}
		log.Printf("[AI处理] 检测到 %d 个 tool calls，开始执行", len(assistantMsg.ToolCalls))

		// 有 tool calls，执行工具
		for _, toolCall := range assistantMsg.ToolCalls {
			// 先验证 tool call 是否有效，无效的直接跳过，不添加到消息历史
			if toolCall.ID == "" {
				log.Printf("tool call ID 为空，跳过执行（不添加到消息历史）")
				continue
			}

			toolName := toolCall.Function.Name
			if toolName == "" {
				log.Printf("工具名称为空, ID=%s，跳过执行（不添加到消息历史）", toolCall.ID)
				continue
			}

			// 检查工具是否存在
			t, exists := cs.toolMap[toolName]
			if !exists {
				log.Printf("工具 %s 不存在，跳过执行（不添加到消息历史）", toolName)
				continue
			}

			// 验证通过，发送工具调用通知给前端
			// 注意：即使发送失败，也要继续执行工具，确保消息历史完整
			toolCallMsg := MessageResponse{
				Type:     "tool_call",
				ToolCall: &toolCall,
			}
			if err := cs.sendMessage(w, toolCallMsg); err != nil {
				log.Printf("发送工具调用消息失败: %v，但继续执行工具", err)
				// 不 continue，继续执行工具，确保消息历史完整
			}

			// 检查参数是否为空
			if toolCall.Function.Arguments == "" {
				log.Printf("警告: 工具 %s 的参数为空，使用空 JSON 对象", toolName)
				toolCall.Function.Arguments = "{}"
			} else {
				// 验证参数是否为有效的 JSON
				var testJSON interface{}
				if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &testJSON); err != nil {
					log.Printf("警告: 工具 %s 的参数不是有效的 JSON: %v, 参数内容: %s", toolName, err, toolCall.Function.Arguments)
				}
			}

			// 执行工具，传入 JSON 格式的参数
			result, err := t.InvokableRun(ctx, toolCall.Function.Arguments)
			if err != nil {
				log.Printf("执行工具 %s 失败: %v", toolName, err)
				result = fmt.Sprintf("错误: %v", err)
			}

			// 发送工具执行结果
			log.Printf("tool [%s] result: %s", toolName, result)
			toolResultMsg := MessageResponse{
				Type:     "tool_result",
				ToolCall: &toolCall,
				Content:  result,
			}
			if err := cs.sendMessage(w, toolResultMsg); err != nil {
				log.Printf("发送工具结果消息失败: %v", err)
			}

			// 将工具执行结果作为 tool message 添加到消息历史
			toolMsg := &schema.Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: toolCall.ID,
				ToolName:   toolName, // 保存工具名称
			}
			messages = append(messages, toolMsg)
			session.AddMessage(toolMsg)

			// 保存工具消息到数据库（工具消息通常是最终的，因为它们是工具执行的结果）
			cs.saveMessageToDB(toolMsg, userID, session.ID, requestID, requestStartedTime, "completed", false)
		}

		// 继续下一轮，让 LLM 基于工具执行结果生成回复
	}

	// 如果达到最大迭代次数，也打印消息历史
	log.Printf("[AI处理] 达到最大迭代次数 (%d)，处理结束", maxIterations)
	// session.PrintMessages()
}

// handleUserRequest 处理用户请求，包括保存用户输入、构建用户消息，然后生成 AI 回复
// w 是 SSE 流写入器，用于发送消息
// session 当前聊天会话
// req 用户请求（包含 user_id）
// requestID 请求 ID，由后端生成
// requestStartedTime 请求开始时间，由后端统一生成，确保同一 request 的所有消息时间一致
func (cs *ChatServer) handleUserRequest(w *bufio.Writer, session *ChatSession, req MessageRequest, requestID string, requestStartedTime time.Time) {

	ctx := context.WithValue(context.Background(), tools.SessionIDKey{}, session.ID)

	// 打印用户发送的 input
	if req.UserInput != nil {
		userInputJSON, err := json.MarshalIndent(req.UserInput, "", "  ")
		if err != nil {
			log.Printf("用户输入 JSON 序列化失败: %v", err)
		} else {
			log.Printf("========== 用户发送的 user_input ==========")
			log.Printf("%s", string(userInputJSON))
			log.Printf("==========================================")
		}
	}

	// 如果提供了 UserInput，自动保存
	if req.UserInput != nil {
		// 转换 ProductImages 格式
		productImages := make([]tools.ImageData, 0, len(req.UserInput.ProductImages))
		for _, img := range req.UserInput.ProductImages {
			productImages = append(productImages, tools.ImageData{
				URL:          img.URL,
				ThumbnailURL: img.ThumbnailURL,
				Filename:     img.Filename,
				Type:         img.Type,
			})
		}

		userInputData := tools.ChatUserInput{
			Brand:         req.UserInput.Brand,
			Product:       req.UserInput.Product,
			SellingPoint:  req.UserInput.SellingPoint,
			CreativeIdea:  req.UserInput.CreativeIdea,
			Slogan:        req.UserInput.Slogan,
			Formula:       req.UserInput.Formula,
			Language:      req.UserInput.Language,
			AspectRatio:   req.UserInput.AspectRatio,
			Style:         req.UserInput.Style,
			ProductImages: productImages,
		}
		_, err := tools.SaveUserInput(ctx, userInputData)
		if err != nil {
			log.Printf("保存用户输入失败: %v", err)
		} else {
			log.Printf("已自动保存用户输入: %+v", userInputData)
		}
	}

	// 获取消息历史并添加用户消息
	messages := session.GetMessages()

	userMessage := &schema.Message{
		Role:    "user",
		Content: req.Content,
	}

	messages = append(messages, userMessage)
	session.AddMessage(userMessage)

	// 保存用户消息到数据库
	cs.saveMessageToDB(userMessage, req.UserID, session.ID, requestID, requestStartedTime, "completed", false)

	// 调用 AI（同步执行，等待完成）
	// 使用相同的 requestStartedTime，确保同一请求的所有消息时间一致
	cs.callAI(w, session, messages, req.UserID, requestID, requestStartedTime)
}

// handleSSE 处理 SSE 连接（使用 Fiber v3 的 SetBodyStreamWriter）
func (cs *ChatServer) HandleSSE(c fiber.Ctx) error {
	// 从查询参数获取会话 ID
	sessionID := c.Query("session_id", "")

	// 解析请求体（在设置流之前）
	var req MessageRequest
	if err := c.Bind().Body(&req); err != nil {
		log.Printf("解析请求体失败: %v", err)
		return c.Status(422).JSON(fiber.Map{
			"error": fmt.Sprintf("解析请求失败: %v", err),
		})
	}

	userID := req.UserID

	// 后端生成 request_id（每次请求生成唯一 ID，用于追踪和幂等性）
	// 使用 UUID 格式，不再依赖 taskID
	requestID := fmt.Sprintf("req-%d-%s", time.Now().UnixNano(), generateRandomString(16))
	log.Printf("后端生成 request_id: %s (user_id: %s)", requestID, userID)

	// 记录请求开始时间（后端统一生成，确保时间准确性和一致性）
	// 注意：这个时间用于同一 request_id 的所有消息，确保排序和追踪的准确性
	requestStartedTime := time.Now()

	// 打印完整的请求体（用于调试）
	reqJSON, _ := json.MarshalIndent(req, "", "  ")
	log.Printf("========== 收到的完整请求 ==========")
	log.Printf("%s", string(reqJSON))
	log.Printf("====================================")

	// 设置 SSE 响应头（必须在写入任何内容之前设置）
	// 注意：CORS 头已经在中间件中设置，这里只需要设置 SSE 特定的响应头
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no") // 禁用 nginx 缓冲
	c.Set("Transfer-Encoding", "chunked")

	// 在 SetBodyStreamWriter 之前获取 context，因为在回调中 c.Context() 可能不可用
	requestCtx := c.Context()

	// 使用 Fiber v3 的 SetBodyStreamWriter 来发送 SSE 数据
	// 注意：SetBodyStreamWriter 会立即返回，StreamWriter 函数会在后台执行
	c.Status(fiber.StatusOK).RequestCtx().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		// 立即发送响应头和第一个消息，确保客户端收到响应
		// 这是关键：必须在 StreamWriter 开始时立即 flush，否则客户端会一直等待
		if _, err := fmt.Fprintf(w, ": connection established\n\n"); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}

		// 判断是否为初始化请求（空消息，用于建立连接和恢复会话）
		// 允许 Content 为空，只要有 user_input（比如只有图片）也应该处理
		hasContent := req.Content != ""
		hasUserInput := req.UserInput != nil && (len(req.UserInput.ProductImages) > 0 ||
			req.UserInput.Brand != "" || req.UserInput.Product != "" ||
			req.UserInput.SellingPoint != "" || req.UserInput.CreativeIdea != "" ||
			req.UserInput.Formula != "" || req.UserInput.Language != "" ||
			req.UserInput.AspectRatio != "" || req.UserInput.Style != "")
		isInitializationRequest := req.Type == "message" && !hasContent && !hasUserInput

		// 获取或创建聊天会话
		var session *ChatSession
		var isNewSession bool
		var shouldSendHistory bool

		// 只有在初始化请求时才执行会话恢复和历史加载逻辑
		// 正常消息请求时，直接获取 session，不执行初始化逻辑
		if isInitializationRequest || req.Type == "reset" {
			// 初始化阶段：处理会话恢复和历史加载
			if sessionID == "" {
				// 新连接，创建新 session
				session = cs.sessionManager.GetOrCreateSession("")
				isNewSession = true
				shouldSendHistory = false
				log.Printf("[新会话] 新 SSE 连接已建立，会话 ID: %s", session.ID)
			} else {
				// 尝试恢复 session
				session = cs.sessionManager.GetSession(sessionID)
				if session == nil {
					// session 不存在（可能是服务重启），尝试从数据库恢复
					// 先检查数据库中是否有该会话的历史消息
					// 注意：使用之前保存的 requestCtx，因为在 StreamWriter 回调中 c.Context() 不可用
					ctx := requestCtx
					if cs.messageRepo != nil {
						repoMessages, err := cs.messageRepo.FindBySessionID(ctx, sessionID)
						if err == nil && len(repoMessages) > 0 {
							// 数据库中有历史消息，使用原来的 sessionID 创建 session 并恢复历史
							// 使用 GetOrCreateSessionWithID 确保使用原来的 sessionID
							session = cs.sessionManager.GetOrCreateSessionWithID(sessionID)
							isNewSession = false
							shouldSendHistory = true
							log.Printf("[恢复会话] 从数据库恢复会话 %s，发现 %d 条历史消息，使用原 sessionID", sessionID, len(repoMessages))
						} else {
							// 数据库中没有历史消息，但使用 URL 中的 sessionID 创建 session（保持一致性）
							// 这样前端和后端都使用相同的 sessionID
							session = cs.sessionManager.GetOrCreateSessionWithID(sessionID)
							isNewSession = true
							shouldSendHistory = false
							log.Printf("[新会话] 尝试恢复会话 %s，但会话不存在且无历史消息，使用原 sessionID 创建新会话: %s", sessionID, session.ID)
						}
					} else {
						// 消息仓库未初始化，使用 URL 中的 sessionID 创建 session（保持一致性）
						session = cs.sessionManager.GetOrCreateSessionWithID(sessionID)
						isNewSession = true
						shouldSendHistory = false
						log.Printf("[新会话] 消息仓库未初始化，使用原 sessionID 创建新会话: %s", session.ID)
					}
				} else {
					// session 存在于内存中
					// 如果内存中已有消息，就返回内存中的历史（发送 history）
					// 如果内存中没有消息，就从数据库加载
					isNewSession = false
					messageCount := len(session.GetMessages())
					if messageCount > 0 {
						// 内存中已有消息，直接使用内存中的消息发送 history
						shouldSendHistory = true // 标记为需要发送 history 给前端，但不需要从 DB 加载
						log.Printf("[恢复会话] SSE 连接已恢复，会话 ID: %s，内存中已有 %d 条消息，将发送内存中的历史", session.ID, messageCount)
					} else {
						// 内存中没有消息，从数据库加载
						shouldSendHistory = true
						log.Printf("[恢复会话] SSE 连接已恢复，会话 ID: %s，内存中无消息，将从数据库加载历史", session.ID)
					}
				}
			}

			// 处理重置请求
			if req.Type == "reset" {
				oldSessionID := session.ID
				// 删除当前 session
				cs.sessionManager.RemoveSession(oldSessionID)
				log.Printf("[重置会话] 删除旧会话: %s", oldSessionID)

				// 创建新 session
				session = cs.sessionManager.GetOrCreateSession("")
				isNewSession = true
				shouldSendHistory = false
				log.Printf("[重置会话] 创建新会话: %s", session.ID)
			}

			// 发送会话 ID 给客户端
			sessionIDMsg := MessageResponse{
				Type:      "session_id",
				SessionID: session.ID,
			}
			if err := cs.sendMessage(w, sessionIDMsg); err != nil {
				log.Printf("发送会话 ID 失败: %v", err)
				return
			}

			// 如果需要发送历史消息给前端，统一从数据库加载到 session（DB → 内存 → 前端）
			// 这样保证状态一致，包括 status 字段
			if shouldSendHistory {
				// 从数据库加载到 session（DB → 内存）
				// 注意：使用之前保存的 requestCtx，因为在 StreamWriter 回调中 c.Context() 不可用
				ctx := requestCtx
				_, repoMessages, err := cs.loadSessionHistoryFromDB(ctx, session, userID)
				if err != nil {
					log.Printf("[历史恢复] 加载历史消息失败: %v", err)
				} else {
					// 从 session 获取消息并发送给前端（内存 → 前端）
					// 只有在加载到消息时才发送 history，如果 DB 中没有消息就不发送
					schemaMessages := session.GetMessages()
					if len(schemaMessages) > 0 {
						historyData := make([]interface{}, 0, len(schemaMessages))
						// schemaMessages 和 repoMessages 按相同顺序排列（由 loadSessionHistoryFromDB 保证）
						for i, schemaMsg := range schemaMessages {
							// 将 schema.Message 转换为前端格式
							// session 中的消息已经按照 request_started_time 正序排列（由 loadSessionHistoryFromDB 保证）
							msgData := cs.convertSchemaMessageToFrontendFormat(schemaMsg)

							// 如果对应的 repoMessage 有 status 字段，添加到 msgData
							if i < len(repoMessages) && repoMessages[i].Status != "" {
								msgData["status"] = repoMessages[i].Status
							}

							historyData = append(historyData, msgData)
						}

						historyMsg := MessageResponse{
							Type:     "history",
							Messages: historyData,
						}
						if err := cs.sendMessage(w, historyMsg); err != nil {
							log.Printf("[历史恢复] 发送历史消息失败: %v", err)
						} else {
							log.Printf("[历史恢复] 成功发送 %d 条历史消息给前端（DB → session → 前端，保持 request_started_time 正序，包含 status 字段）", len(historyData))
						}
					} else {
						log.Printf("[历史恢复] 数据库中没有历史消息，不发送 history")
					}
				}
			}

			// 只有新 session 时才初始化欢迎语
			if isNewSession {
				// 初始化会话时使用当前的 requestStartedTime 和 requestID
				if err := cs.initializeNewSession(w, session, userID, requestID, requestStartedTime); err != nil {
					log.Printf("初始化新会话失败: %v", err)
					return
				}
			}
		} else {
			// 正常消息请求：直接获取 session，不执行初始化逻辑
			if sessionID == "" {
				// 没有 sessionID，创建新 session
				session = cs.sessionManager.GetOrCreateSession("")
				log.Printf("[正常消息] 没有 sessionID，创建新会话: %s", session.ID)
			} else {
				// 使用现有的 sessionID 获取 session
				session = cs.sessionManager.GetSession(sessionID)
				if session == nil {
					// session 不存在，创建新 session（使用提供的 sessionID）
					session = cs.sessionManager.GetOrCreateSessionWithID(sessionID)
					log.Printf("[正常消息] session 不存在，使用 sessionID 创建新会话: %s", session.ID)
				} else {
					log.Printf("[正常消息] 使用现有会话: %s", session.ID)
				}
			}

			// 发送会话 ID 给客户端（保持一致性）
			sessionIDMsg := MessageResponse{
				Type:      "session_id",
				SessionID: session.ID,
			}
			if err := cs.sendMessage(w, sessionIDMsg); err != nil {
				log.Printf("发送会话 ID 失败: %v", err)
				return
			}
		}

		// 处理用户消息（正常消息请求）
		if req.Type == "message" && (hasContent || hasUserInput) {
			log.Printf("处理用户消息: hasContent=%v, hasUserInput=%v, userID=%s, requestID=%s", hasContent, hasUserInput, userID, requestID)
			// 使用统一的 requestStartedTime
			cs.handleUserRequest(w, session, req, requestID, requestStartedTime)
		} else if req.Type == "message" && !isInitializationRequest {
			log.Printf("跳过空消息: Content='%s', UserInput=%v", req.Content, req.UserInput)
		}

		// 消息处理完成，连接会自动关闭
		// 注意：SSE 连接在发送完所有消息后应该关闭，不需要心跳保持
		// 每次用户消息都是独立的请求-响应模式，不是长连接
	}))

	return nil
}
