# 混合流式 Block 协议（精简版）

## 目标
在**保证严格结构化输出**的前提下，实现**真正的流式用户体验**。

---

## 核心思想（一句话）

- **TextBlock：按 token 流式输出**（真正“打字感”）
- **其他 Block：按完整 Block 一次性输出**（保证语义完整）
- **流的是语义单元，而不是 JSON 字符串**

---

## 一、语义层（AI 认知协议）

> 这是 AI“认为自己在输出的结构”，与是否流式无关

### Message
```ts
Message = {
  role: 'assistant'
  content: ContentBlock[]
}
```

### ContentBlock 联合类型

```ts
TextBlock = {
  type: 'text'
  text: string
}

ImageBlock = {
  type: 'image'
  image_url: string
  alt?: string
}

VideoBlock = {
  type: 'video'
  video_url: string
  poster?: string
  aria_label?: string
}

AudioBlock = {
  type: 'audio'
  audio_url: string
  title?: string
  format?: string
}

ActionBlock = {
  type: 'action'
  label: string
  action: 'open_url' | 'submit' | 'copy'
  value: string
}

CollapseBlock = {
  type: 'collapse'
  summary: string
  content: ContentBlock[]
}

TriggerBlock = {
  type: 'trigger'
  action: 'start_production'
}

ChoiceBlock = {
  type: 'choice'
  title?: string
  options: Array<{ label: string, value: string }>
  multiple?: boolean
  selected?: string[]
}
```

---

## 二、传输层（Streaming 协议）

> 这是「如何把 AI 的输出一点点送到前端」的协议

### MessageResponse 事件类型

**实际实现使用的事件类型：**

```ts
MessageResponse =
  | { type: 'session_id'; session_id: string }
  | { type: 'content'; content: string }  // 流式 JSON 字符串（包含 ContentBlock[]）
  | { type: 'tool_call'; tool_call: ToolCall }
  | { type: 'tool_result'; tool_call: ToolCall; content: string }
  | { type: 'done' }
  | { type: 'error'; error: string }
```

**注意：** 当前实现中，`content` 类型的事件包含流式输出的 JSON 字符串，前端通过 `streamingBlockParser` 增量解析 JSON 来提取 ContentBlock 和文本内容，实现流式显示效果。

---

## 三、流式规则（实际实现）

**当前实现方式：**

1. **后端流式输出 JSON 字符串**：AI 模型输出包含 ContentBlock[] 的 JSON 对象，后端将其作为字符串流式发送
2. **前端增量解析**：前端使用 `streamingBlockParser` 增量解析 JSON 字符串
   - 当 JSON 完整时，提取所有 ContentBlock
   - 当 JSON 不完整时，尝试提取文本内容用于流式显示
3. **TextBlock 流式显示**：通过解析 JSON 字符串中的 `text` 字段，实现文本的流式显示效果
4. **其他 Block**：Image / Video / Audio / Action / Collapse / Trigger / Choice 等 Block 在 JSON 完整解析后一次性显示
5. **done 事件**：当流式输出完成时，发送 `done` 事件，前端进行最终解析并移除 `thinking` 状态的 Block

---

## 四、前端渲染模型

前端通过 SSE 接收事件并解析：

```ts
onEvent(event) {
  switch (event.type) {
    case 'session_id': saveSessionId(event.session_id); break;
    case 'content': 
      // 使用 streamingBlockParser 增量解析 JSON
      const result = parser.addChunk(event.content);
      updateUI(result.currentBlocks); // 实时更新 UI
      break;
    case 'tool_call': showToolCall(event.tool_call); break;
    case 'tool_result': showToolResult(event.tool_call, event.content); break;
    case 'done': 
      // 最终解析，移除 thinking blocks
      const finalBlocks = parser.finalize();
      renderFinalBlocks(finalBlocks);
      break;
    case 'error': showError(event.error); break;
  }
}
```

效果：
- 文本：通过解析 JSON 字符串中的 text 字段，实现实时逐字显示
- 视频 / 图片 / 按钮 / 选择框：JSON 完整解析后立即显示

---

## 五、AI Prompt 中必须包含的关键规则

> 否则模型无法配合流式协议

- 输出必须是有效的 JSON 格式，包含 `role: "assistant"` 和 `content: ContentBlock[]`
- TextBlock 的文本内容会在 JSON 流式输出过程中被前端解析并实时显示
- 非 TextBlock（Image / Video / Audio / Action / Collapse / Trigger / Choice）必须在内容完整后再输出
- Demo / 示例 / 体验类内容，必须使用 media block（VideoBlock / ImageBlock）
- 禁止把可播放媒体 URL 放入 TextBlock
- 使用 ChoiceBlock 时，必须提供明确的 `options` 数组
- 使用 TriggerBlock 触发生产流程时，action 必须是 `"start_production"`

---

## 六、设计原则（记住这一句就够了）

> **文本承载“思考过程”，Block 承载“决策结果”。**

---

## 七、实现细节

**后端实现（Go）：**
- 使用 `cloudwego/eino` 库调用 OpenAI API，获取流式响应
- 通过 `collectStreamMessage` 收集流式消息，实时发送 `content` 类型事件
- 每个 `content` 事件包含 JSON 字符串片段，前端累积后解析

**前端实现（React）：**
- 使用 `streamingBlockParser` 增量解析 JSON 字符串
- 支持从部分 JSON 中提取文本内容，实现流式显示
- 在 `done` 事件时进行最终解析，确保所有 Block 正确显示

**数据存储（MongoDB）：**
- 使用 `repos/message_repo.go` 保存完整的 Message 对象
- Message 包含 `user_id`, `task_id`, `request_id` 用于数据隔离
- ContentBlock[] 存储在 Message 的 `content` 字段中

---

## 结论

- JSON 并不会破坏流式体验
- 错的是“一次性 JSON”，不是结构化本身
- **混合流式是结构化 AI UI 的唯一正确解**

