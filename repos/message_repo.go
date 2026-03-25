package repos

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ContentBlock 消息内容块，支持多种类型的富文本内容
type ContentBlock struct {
	// === 通用字段 ===
	Type string `bson:"type" json:"type"` // 必填：block 类型 "text" | "image" | "video" | "audio" | "action" | "choice" | "collapse" | "trigger" | "thinking"

	// === 文本内容（text, thinking）===
	Text string `bson:"text,omitempty" json:"text,omitempty"` // 文本内容

	// === 图片（image）===
	ImageURL     string `bson:"image_url,omitempty" json:"image_url,omitempty"`         // 图片 URL
	ThumbnailURL string `bson:"thumbnail_url,omitempty" json:"thumbnail_url,omitempty"` // 缩略图 URL
	Alt          string `bson:"alt,omitempty" json:"alt,omitempty"`                     // 图片替代文本

	// === 视频（video）===
	VideoURL string `bson:"video_url,omitempty" json:"video_url,omitempty"` // 视频 URL
	Poster   string `bson:"poster,omitempty" json:"poster,omitempty"`       // 视频封面

	// === 音频（audio）===
	AudioURL string `bson:"audio_url,omitempty" json:"audio_url,omitempty"` // 音频 URL
	Title    string `bson:"title,omitempty" json:"title,omitempty"`         // 标题（audio, choice）

	// === 操作按钮（action）===
	Label  string `bson:"label,omitempty" json:"label,omitempty"`   // 按钮文字
	Action string `bson:"action,omitempty" json:"action,omitempty"` // 操作类型："open_url" | "copy" | "submit" | "start_production"
	Value  string `bson:"value,omitempty" json:"value,omitempty"`   // 操作值（URL、文本等）

	// === 选择框（choice）===
	Multiple bool                     `bson:"multiple,omitempty" json:"multiple,omitempty"` // 是否多选
	Options  []map[string]interface{} `bson:"options,omitempty" json:"options,omitempty"`   // 选项列表 [{label, value}]

	// === 折叠区域（collapse）===
	Summary string         `bson:"summary,omitempty" json:"summary,omitempty"` // 折叠区域标题
	Content []ContentBlock `bson:"content,omitempty" json:"content,omitempty"` // 嵌套内容块
}

// ToolCallFunction 工具调用的函数信息
type ToolCallFunction struct {
	Name      string `bson:"name" json:"name"`                               // 函数名称
	Arguments string `bson:"arguments,omitempty" json:"arguments,omitempty"` // 函数参数（JSON 字符串）
}

// ToolCall 工具调用信息
type ToolCall struct {
	ID       string           `bson:"id" json:"id"`                         // 工具调用 ID
	Type     string           `bson:"type,omitempty" json:"type,omitempty"` // 类型，通常为 "function"
	Function ToolCallFunction `bson:"function" json:"function"`             // 函数信息
}

// MessageMetadata 消息的扩展元数据
// 用于存储非核心的扩展信息，如客户端版本、来源、调试信息等
// 根据实际需要添加字段
type MessageMetadata struct {
	// 未来可以添加：
	// ClientVersion  string                 `bson:"client_version,omitempty" json:"client_version,omitempty"`
	// Source         string                 `bson:"source,omitempty" json:"source,omitempty"`
	// DebugInfo      map[string]interface{} `bson:"debug_info,omitempty" json:"debug_info,omitempty"`
	// CustomFields   map[string]interface{} `bson:"custom_fields,omitempty" json:"custom_fields,omitempty"`
}

// Message 对话消息数据模型
type Message struct {
	ID                 primitive.ObjectID `bson:"_id,omitempty" json:"_id,omitempty"`                   // MongoDB 自动生成
	UserID             string             `bson:"user_id" json:"user_id"`                               // 用户 ID
	SessionID          string             `bson:"session_id" json:"session_id"`                         // 会话 ID（后端管理的会话标识）
	RequestID          string             `bson:"request_id" json:"request_id"`                         // 一次 AI 请求 / SSE 流 ID
	Role               string             `bson:"role" json:"role"`                                     // 消息角色：user | assistant | tool | system
	Content            []ContentBlock     `bson:"content" json:"content"`                               // 消息内容，可支持多段/富文本
	ToolCalls          []ToolCall         `bson:"tool_calls,omitempty" json:"tool_calls,omitempty"`     // 工具调用列表（assistant 角色使用）
	ToolCallID         string             `bson:"tool_call_id,omitempty" json:"tool_call_id,omitempty"` // 工具调用 ID（tool 角色使用）
	ToolName           string             `bson:"tool_name,omitempty" json:"tool_name,omitempty"`       // 工具名称（tool 角色使用）
	IsFinal            bool               `bson:"is_final" json:"is_final"`                             // 是否是 request 的最终输出
	CreatedTime        time.Time          `bson:"created_time" json:"created_time"`                     // 当前 message 写入数据库时间
	UpdatedTime        time.Time          `bson:"updated_time" json:"updated_time"`                     // 最后更新时间
	RequestStartedTime time.Time          `bson:"request_started_time" json:"request_started_time"`     // request 开始时间，用于会话内排序
	Status             string             `bson:"status,omitempty" json:"status,omitempty"`             // 流式生成/完成/出错：streaming | completed | failed
	Model              string             `bson:"model,omitempty" json:"model,omitempty"`               // 使用的 AI 模型
	Provider           string             `bson:"provider,omitempty" json:"provider,omitempty"`         // 服务提供商
	Metadata           *MessageMetadata   `bson:"metadata,omitempty" json:"metadata,omitempty"`         // 可扩展元数据（根据需要添加字段）
}

// MessageRepository 消息仓库
type MessageRepository struct {
	collection *mongo.Collection
}

// NewMessageRepository 创建消息仓库
func NewMessageRepository(db *mongo.Database) *MessageRepository {
	collection := db.Collection("ai-messages")

	return &MessageRepository{
		collection: collection,
	}
}

// SaveMessage 保存消息，返回消息 ID（字符串格式）
func (r *MessageRepository) SaveMessage(ctx context.Context, msg *Message) (string, error) {
	if msg.ID.IsZero() {
		msg.ID = primitive.NewObjectID()
	}
	now := time.Now()
	if msg.CreatedTime.IsZero() {
		msg.CreatedTime = now
	}
	if msg.UpdatedTime.IsZero() {
		msg.UpdatedTime = now
	}
	if msg.RequestStartedTime.IsZero() {
		msg.RequestStartedTime = msg.CreatedTime
	}

	_, err := r.collection.InsertOne(ctx, msg)
	if err != nil {
		return "", fmt.Errorf("保存消息失败: %w", err)
	}

	return msg.ID.Hex(), nil
}

// UpdateMessageByID 通过消息 ID 更新消息（主要用于更新流式生成的消息）
// 更新 msg 中所有非零值字段
func (r *MessageRepository) UpdateMessageByID(ctx context.Context, msgID string, msg *Message) error {
	if msgID == "" {
		return fmt.Errorf("消息 ID 不能为空")
	}

	objectID, err := primitive.ObjectIDFromHex(msgID)
	if err != nil {
		return fmt.Errorf("无效的消息 ID: %w", err)
	}

	// 构建更新文档
	updates := bson.M{
		"updated_time": time.Now(), // 更新修改时间
	}

	// 更新所有字段
	// 只有当 role 不为空时才更新，避免覆盖数据库中原有的有效 role
	if msg.Role != "" {
		updates["role"] = msg.Role
	}
	if msg.Content != nil {
		updates["content"] = msg.Content
	}
	if msg.ToolCalls != nil {
		updates["tool_calls"] = msg.ToolCalls
	}
	if msg.ToolCallID != "" {
		updates["tool_call_id"] = msg.ToolCallID
	}
	if msg.ToolName != "" {
		updates["tool_name"] = msg.ToolName
	}
	updates["is_final"] = msg.IsFinal
	if msg.Status != "" {
		updates["status"] = msg.Status
	}
	if msg.Model != "" {
		updates["model"] = msg.Model
	}
	if msg.Provider != "" {
		updates["provider"] = msg.Provider
	}
	if msg.Metadata != nil {
		updates["metadata"] = msg.Metadata
	}

	// 使用消息 ID 作为查询条件
	filter := bson.M{
		"_id": objectID,
	}
	updateDoc := bson.M{"$set": updates}

	result, err := r.collection.UpdateOne(ctx, filter, updateDoc)
	if err != nil {
		return fmt.Errorf("通过 ID 更新消息失败: %w", err)
	}

	if result.MatchedCount == 0 {
		return fmt.Errorf("消息不存在: msg_id=%s", msgID)
	}

	return nil
}

// FindBySessionID 根据 session_id 查询消息列表，按 request_started_time 和 created_time 排序
// 先按 request_started_time 排序（标识不同 request），如果相同则按 created_time 排序（确保同一 request 内的消息顺序正确）
// 注意：同一 request 内的消息（user、assistant with tool_calls、tool、assistant final）会有相同的 request_started_time
// 但它们的 created_time 不同，所以需要用 created_time 作为二级排序
func (r *MessageRepository) FindBySessionID(ctx context.Context, sessionID string) ([]*Message, error) {
	filter := bson.M{
		"session_id": sessionID,
	}
	opts := options.Find().SetSort(bson.D{
		{Key: "request_started_time", Value: 1}, // 先按 request 开始时间排序
		{Key: "created_time", Value: 1},         // 当 request_started_time 相同时，按创建时间排序
	})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("查询消息失败: %w", err)
	}
	defer cursor.Close(ctx)

	var messages []*Message
	if err := cursor.All(ctx, &messages); err != nil {
		return nil, fmt.Errorf("解析消息失败: %w", err)
	}

	return messages, nil
}

// FindByID 根据 _id 查询单条消息
func (r *MessageRepository) FindByID(ctx context.Context, msgID string) (*Message, error) {
	if msgID == "" {
		return nil, fmt.Errorf("消息 ID 不能为空")
	}

	objectID, err := primitive.ObjectIDFromHex(msgID)
	if err != nil {
		return nil, fmt.Errorf("无效的消息 ID: %w", err)
	}

	filter := bson.M{
		"_id": objectID,
	}

	var msg Message
	err = r.collection.FindOne(ctx, filter).Decode(&msg)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("消息不存在或无权访问: %s", msgID)
		}
		return nil, fmt.Errorf("查询消息失败: %w", err)
	}

	return &msg, nil
}
