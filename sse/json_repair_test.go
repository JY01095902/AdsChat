package sse

import (
	"encoding/json"
	"testing"

	"github.com/minus-ai-org/ads-chat/repos"
)

func TestTryRepairIncompleteJSON(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantRepaired bool
		wantValid    bool
	}{
		{
			name:         "完整的 JSON 对象",
			input:        `{"key": "value"}`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "完整的 JSON 数组",
			input:        `[1, 2, 3]`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON 对象 - 缺少右括号",
			input:        `{"key": "value"`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON 对象 - 缺少多个右括号",
			input:        `{"outer": {"inner": "value"`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON 数组 - 缺少右方括号",
			input:        `[1, 2, 3`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON 字符串 - 缺少引号",
			input:        `"hello world`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON - 用户提供的例子1",
			input:        "{\n  \"role\": \"assistant\",\n  \"content\": [\n    {\n      \"type\": \"text\",\n      \"text\": \"好的，我们快进：我只需补齐一个关键信息。\"\n    },\n    {\n      \"type\": \"choice\",\n      \"title\": \"请选择本支单条\"",
			wantRepaired: true, // 现在可以成功修复了
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON - 用户提供的例子2",
			input:        "{\n  \"role\": \"",
			wantRepaired: true, // 现在可以成功修复为 {"role": ""}
			wantValid:    true,
		},
		{
			name:         "空字符串",
			input:        ``,
			wantRepaired: false,
			wantValid:    false,
		},
		{
			name:         "纯文本（不是 JSON）",
			input:        `hello world`,
			wantRepaired: false,
			wantValid:    false,
		},
		{
			name:         "不完整的 JSON - 嵌套对象",
			input:        `{"a": {"b": {"c": "value"`,
			wantRepaired: true,
			wantValid:    true,
		},
		{
			name:         "不完整的 JSON - 数组包含对象",
			input:        `{"items": [{"id": 1}`,
			wantRepaired: true,
			wantValid:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repaired, gotRepaired := TryRepairIncompleteJSON(tt.input)

			if gotRepaired != tt.wantRepaired {
				t.Errorf("TryRepairIncompleteJSON() gotRepaired = %v, want %v", gotRepaired, tt.wantRepaired)
			}

			if gotRepaired {
				// 验证修复后的 JSON 是否有效
				var testJSON interface{}
				err := json.Unmarshal([]byte(repaired), &testJSON)
				isValid := err == nil

				if isValid != tt.wantValid {
					t.Errorf("TryRepairIncompleteJSON() repaired JSON validity = %v, want %v, error: %v", isValid, tt.wantValid, err)
					t.Logf("Repaired JSON: %s", repaired)
				}
			}
		})
	}
}

func TestExtractContentBlocksFromText(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantBlocks int
		wantNil    bool
	}{
		{
			name:       "空字符串",
			input:      ``,
			wantBlocks: 0,
			wantNil:    true,
		},
		{
			name:       "纯文本（不是 JSON）",
			input:      `hello world`,
			wantBlocks: 0,
			wantNil:    true,
		},
		{
			name:       "完整的消息对象",
			input:      `{"role": "assistant", "content": [{"type": "text", "text": "Hello"}]}`,
			wantBlocks: 1,
			wantNil:    false,
		},
		{
			name:       "不完整的消息对象 - 用户例子1",
			input:      "{\n  \"role\": \"assistant\",\n  \"content\": [\n    {\n      \"type\": \"text\",\n      \"text\": \"好的，我们快进：我只需补齐一个关键信息。\"\n    },\n    {\n      \"type\": \"choice\",\n      \"title\": \"请选择本支单条\"",
			wantBlocks: 2, // 现在可以提取出第一个完整的 text block 和第二个不完整的 choice block
			wantNil:    false,
		},
		{
			name:       "不完整的消息对象 - 用户例子2",
			input:      "{\n  \"role\": \"",
			wantBlocks: 0,
			wantNil:    false, // 修复后是完整的消息对象但没有 content，返回空数组而不是 nil
		},
		{
			name:       "完整的 ContentBlock 数组",
			input:      `[{"type": "text", "text": "Hello"}, {"type": "text", "text": "World"}]`,
			wantBlocks: 2,
			wantNil:    false,
		},
		{
			name:       "不完整的 ContentBlock 数组",
			input:      `[{"type": "text", "text": "Hello"}]`,
			wantBlocks: 1,
			wantNil:    false,
		},
		{
			name:       "包含多个 content blocks",
			input:      `{"role": "assistant", "content": [{"type": "text", "text": "Hello"}, {"type": "choice", "title": "Choose"}]}`,
			wantBlocks: 2,
			wantNil:    false,
		},
		{
			name:       "不完整的 JSON 但可以修复",
			input:      `{"role": "assistant", "content": [{"type": "text", "text": "Hello"}]}`,
			wantBlocks: 1,
			wantNil:    false,
		},
		{
			name:       "以 [ 开头的数组",
			input:      `[{"type": "text", "text": "test"}`,
			wantBlocks: 1,
			wantNil:    false,
		},
		{
			name:       "从数据库加载的不完整数据 - text block 中包含不完整的 JSON",
			input:      "{\n  \"role\": \"assistant\",\n  \"content\": [\n    {\n      \"type\": \"text\",\n      \"text\": \"好的，我们快进：我只需补齐一个关键信息。\"\n    },\n    {\n      \"type\": \"choice\",\n      \"title\": \"请选择本支单条\"",
			wantBlocks: 2, // 现在可以成功修复并提取出 2 个 blocks（text 和 choice）
			wantNil:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := ExtractContentBlocksFromText(tt.input)

			if tt.wantNil {
				if blocks != nil {
					t.Errorf("ExtractContentBlocksFromText() = %v, want nil", blocks)
				}
			} else {
				if blocks == nil {
					t.Errorf("ExtractContentBlocksFromText() = nil, want %d blocks", tt.wantBlocks)
					return
				}

				if len(blocks) != tt.wantBlocks {
					t.Errorf("ExtractContentBlocksFromText() got %d blocks, want %d", len(blocks), tt.wantBlocks)
					t.Logf("Blocks: %+v", blocks)
				}
			}
		})
	}
}

// TestExtractContentBlocksFromText_IncompleteJSON 测试不完整 JSON 的各种情况
func TestExtractContentBlocksFromText_IncompleteJSON(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantNil    bool
		minBlocks  int
		checkFirst func(*testing.T, []repos.ContentBlock)
	}{
		{
			name:      "只有 role 字段",
			input:     "{\n  \"role\": \"",
			wantNil:   false,
			minBlocks: 0,
			checkFirst: func(t *testing.T, blocks []repos.ContentBlock) {
				// 修复后是完整的消息对象但没有 content，返回空数组
				if blocks == nil {
					t.Error("Expected empty array, got nil")
				} else if len(blocks) != 0 {
					t.Errorf("Expected empty array, got %d blocks", len(blocks))
				}
			},
		},
		{
			name:      "不完整的消息对象",
			input:     "{\n  \"role\": \"assistant\",\n  \"content\": [\n    {\n      \"type\": \"text\",\n      \"text\": \"好的，我们快进：我只需补齐一个关键信息。\"\n    },\n    {\n      \"type\": \"choice\",\n      \"title\": \"请选择本支单条\"",
			wantNil:   false,
			minBlocks: 1,
			checkFirst: func(t *testing.T, blocks []repos.ContentBlock) {
				if len(blocks) < 1 {
					t.Fatalf("Expected at least 1 block, got %d", len(blocks))
				}
				if blocks[0].Type != "text" {
					t.Errorf("First block type = %s, want text", blocks[0].Type)
				}
				expectedText := "好的，我们快进：我只需补齐一个关键信息。"
				if blocks[0].Text != expectedText {
					t.Errorf("First block text = %q, want %q", blocks[0].Text, expectedText)
				}
				if len(blocks) > 1 && blocks[1].Type != "choice" {
					t.Errorf("Second block type = %s, want choice", blocks[1].Type)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := ExtractContentBlocksFromText(tt.input)
			if tt.wantNil {
				if blocks != nil {
					t.Errorf("Expected nil, got %v", blocks)
				}
			} else {
				if blocks == nil {
					t.Errorf("Expected non-nil, got nil")
					return
				}
				if len(blocks) < tt.minBlocks {
					t.Errorf("Expected at least %d blocks, got %d", tt.minBlocks, len(blocks))
				}
				if tt.checkFirst != nil {
					tt.checkFirst(t, blocks)
				}
			}
		})
	}
}

func TestTryRepairIncompleteJSON_EdgeCases(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		description string
	}{
		{
			name:        "转义的引号",
			input:       `{"key": "value with \"quotes\""`,
			description: "包含转义引号的 JSON 字符串",
		},
		{
			name:        "转义的反斜杠",
			input:       `{"key": "value with \\backslash"`,
			description: "包含转义反斜杠的 JSON 字符串",
		},
		{
			name:        "多层嵌套",
			input:       `{"a": {"b": {"c": {"d": "value"`,
			description: "多层嵌套的 JSON 对象",
		},
		{
			name:        "数组和对象混合",
			input:       `{"items": [{"id": 1}, {"id": 2`,
			description: "包含数组的对象，数组中有对象",
		},
		{
			name:        "只有左括号",
			input:       `{`,
			description: "只有左括号的情况",
		},
		{
			name:        "只有左方括号",
			input:       `[`,
			description: "只有左方括号的情况",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repaired, gotRepaired := TryRepairIncompleteJSON(tt.input)

			if gotRepaired {
				// 验证修复后的 JSON 是否有效
				var testJSON interface{}
				err := json.Unmarshal([]byte(repaired), &testJSON)
				if err != nil {
					t.Errorf("TryRepairIncompleteJSON() repaired JSON is invalid: %v", err)
					t.Logf("Input: %s", tt.input)
					t.Logf("Repaired: %s", repaired)
					t.Logf("Description: %s", tt.description)
				}
			}
		})
	}
}

func BenchmarkTryRepairIncompleteJSON(b *testing.B) {
	testCases := []string{
		`{"key": "value"}`,
		`{"key": "value"`,
		`{"a": {"b": {"c": "value"`,
		`[1, 2, 3`,
		`{"role": "assistant", "content": [{"type": "text", "text": "Hello"`,
	}

	for _, tc := range testCases {
		b.Run("", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				TryRepairIncompleteJSON(tc)
			}
		})
	}
}

func BenchmarkExtractContentBlocksFromText(b *testing.B) {
	testCases := []string{
		`{"role": "assistant", "content": [{"type": "text", "text": "Hello"}]}`,
		`{"role": "assistant", "content": [{"type": "text", "text": "Hello"`,
		`[{"type": "text", "text": "Hello"}`,
		`{\n  \"role\": \"assistant\",\n  \"content\": [\n    {\n      \"type\": \"text\",\n      \"text\": \"好的，我们快进：我只需补齐一个关键信息。\"\n    },\n    {\n      \"type\": \"choice\",\n      \"title\": \"请选择本支单条"`,
	}

	for _, tc := range testCases {
		b.Run("", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				ExtractContentBlocksFromText(tc)
			}
		})
	}
}
