package sse

import (
	"encoding/json"
	"log"
	"strings"

	"github.com/minus-ai-org/ads-chat/repos"
)

// TryRepairIncompleteJSON 尝试修复不完整的 JSON 字符串
// 返回修复后的 JSON 字符串和是否成功
// 通过检查符号是否成对来补全缺失的闭合符号
func TryRepairIncompleteJSON(jsonStr string) (string, bool) {
	jsonStr = strings.TrimSpace(jsonStr)
	if jsonStr == "" {
		return jsonStr, false
	}

	// 如果已经是完整的 JSON，直接返回
	var testJSON interface{}
	if err := json.Unmarshal([]byte(jsonStr), &testJSON); err == nil {
		return jsonStr, true
	}

	// 尝试修复不完整的 JSON
	repaired := jsonStr
	repaired = strings.TrimSpace(repaired)

	// 如果末尾有逗号，先移除（因为 JSON 不允许末尾逗号）
	// 例如：{"role": "assistant",} -> {"role": "assistant"}
	if strings.HasSuffix(repaired, ",") {
		repaired = strings.TrimSuffix(repaired, ",")
		repaired = strings.TrimSpace(repaired)
	}

	// 使用栈来跟踪所有未闭合的符号（", ', {, [, }, ]）
	var stack []byte
	escaped := false

	// 遍历字符串，跟踪未闭合的符号
	for i := 0; i < len(repaired); i++ {
		char := repaired[i]

		if escaped {
			escaped = false
			continue
		}

		if char == '\\' {
			escaped = true
			continue
		}

		// 处理所有成对的符号
		switch char {
		case '"':
			// 双引号：如果栈顶是双引号，则匹配；否则入栈
			if len(stack) > 0 && stack[len(stack)-1] == '"' {
				stack = stack[:len(stack)-1]
			} else {
				stack = append(stack, '"')
			}
		case '\'':
			// 单引号：如果栈顶是单引号，则匹配；否则入栈
			if len(stack) > 0 && stack[len(stack)-1] == '\'' {
				stack = stack[:len(stack)-1]
			} else {
				stack = append(stack, '\'')
			}
		case '{':
			// 左大括号：只有在非字符串状态下才入栈
			if len(stack) == 0 || (stack[len(stack)-1] != '"' && stack[len(stack)-1] != '\'') {
				stack = append(stack, '{')
			}
		case '[':
			// 左方括号：只有在非字符串状态下才入栈
			if len(stack) == 0 || (stack[len(stack)-1] != '"' && stack[len(stack)-1] != '\'') {
				stack = append(stack, '[')
			}
		case '}':
			// 右大括号：只有在非字符串状态下才匹配
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				stack = stack[:len(stack)-1]
			}
		case ']':
			// 右方括号：只有在非字符串状态下才匹配
			if len(stack) > 0 && stack[len(stack)-1] == '[' {
				stack = stack[:len(stack)-1]
			}
		}
	}

	// 补全未闭合的符号（从后往前补，保持顺序）
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i] {
		case '"':
			repaired += `"`
		case '\'':
			repaired += `'`
		case '{':
			repaired += "}"
		case '[':
			repaired += "]"
		}
	}

	// 再次尝试解析
	if err := json.Unmarshal([]byte(repaired), &testJSON); err == nil {
		return repaired, true
	}

	// 如果修复后仍然无效，尝试移除末尾的逗号后再次修复
	// 例如：{"role": "assistant",} -> {"role": "assistant"}
	trimmed := strings.TrimSpace(repaired)
	if strings.HasSuffix(trimmed, ",") {
		trimmed = strings.TrimSuffix(trimmed, ",")
		trimmed = strings.TrimSpace(trimmed)
		// 检查是否需要补全符号
		var stackForComma []byte
		escapedForComma := false
		for i := 0; i < len(trimmed); i++ {
			char := trimmed[i]
			if escapedForComma {
				escapedForComma = false
				continue
			}
			if char == '\\' {
				escapedForComma = true
				continue
			}
			switch char {
			case '"':
				if len(stackForComma) > 0 && stackForComma[len(stackForComma)-1] == '"' {
					stackForComma = stackForComma[:len(stackForComma)-1]
				} else {
					stackForComma = append(stackForComma, '"')
				}
			case '{':
				if len(stackForComma) == 0 || (stackForComma[len(stackForComma)-1] != '"' && stackForComma[len(stackForComma)-1] != '\'') {
					stackForComma = append(stackForComma, '{')
				}
			case '[':
				if len(stackForComma) == 0 || (stackForComma[len(stackForComma)-1] != '"' && stackForComma[len(stackForComma)-1] != '\'') {
					stackForComma = append(stackForComma, '[')
				}
			case '}':
				if len(stackForComma) > 0 && stackForComma[len(stackForComma)-1] == '{' {
					stackForComma = stackForComma[:len(stackForComma)-1]
				}
			case ']':
				if len(stackForComma) > 0 && stackForComma[len(stackForComma)-1] == '[' {
					stackForComma = stackForComma[:len(stackForComma)-1]
				}
			}
		}
		// 补全符号
		repairedWithoutComma := trimmed
		for i := len(stackForComma) - 1; i >= 0; i-- {
			switch stackForComma[i] {
			case '"':
				repairedWithoutComma += `"`
			case '\'':
				repairedWithoutComma += `'`
			case '{':
				repairedWithoutComma += "}"
			case '[':
				repairedWithoutComma += "]"
			}
		}
		// 验证修复后的 JSON
		if err := json.Unmarshal([]byte(repairedWithoutComma), &testJSON); err == nil {
			return repairedWithoutComma, true
		}
	}

	return jsonStr, false
}

// extractPartialContentBlocks 从不完整的 JSON 中尝试提取部分完整的 content blocks
func extractPartialContentBlocks(text string) []repos.ContentBlock {
	contentStart := strings.Index(text, `"content":`)
	if contentStart == -1 {
		return nil
	}

	// 找到 content 数组的开始位置
	arrayStart := strings.Index(text[contentStart:], `[`)
	if arrayStart == -1 {
		return nil
	}
	arrayStart += contentStart

	// 尝试提取 content 数组中的 blocks
	// 从数组开始位置向后查找，尝试找到完整的 block
	var blocks []repos.ContentBlock

	// 查找第一个完整的 block（以 { 开始，以 } 结束）
	pos := arrayStart + 1 // 跳过 [
	for pos < len(text) {
		// 跳过空白字符
		for pos < len(text) && (text[pos] == ' ' || text[pos] == '\n' || text[pos] == '\t' || text[pos] == '\r') {
			pos++
		}
		if pos >= len(text) {
			break
		}

		// 如果不是 { 开头，跳过
		if text[pos] != '{' {
			pos++
			continue
		}

		// 尝试找到这个 block 的结束位置
		blockStart := pos
		braceCount := 0
		inString := false
		escaped := false

		for pos < len(text) {
			char := text[pos]

			if escaped {
				escaped = false
				pos++
				continue
			}

			if char == '\\' {
				escaped = true
				pos++
				continue
			}

			if char == '"' {
				inString = !inString
				pos++
				continue
			}

			if !inString {
				if char == '{' {
					braceCount++
				} else if char == '}' {
					braceCount--
					if braceCount == 0 {
						// 找到了一个完整的 block
						blockJSON := text[blockStart : pos+1]
						var block repos.ContentBlock
						if err := json.Unmarshal([]byte(blockJSON), &block); err == nil {
							blocks = append(blocks, block)
						}
						pos++
						break
					}
				}
			}
			pos++
		}

		// 如果 block 不完整，尝试修复
		if braceCount != 0 && len(blocks) > 0 {
			incompleteBlockJSON := text[blockStart:pos]
			repairedBlockJSON, repaired := TryRepairIncompleteJSON(incompleteBlockJSON)
			if repaired {
				var block repos.ContentBlock
				if err := json.Unmarshal([]byte(repairedBlockJSON), &block); err == nil && block.Type != "" {
					blocks = append(blocks, block)
					log.Printf("[部分提取] 修复并提取出一个不完整的 block: type=%s", block.Type)
				}
			}
			break
		}

		// 跳过逗号和空白字符，准备下一个 block
		for pos < len(text) && (text[pos] == ',' || text[pos] == ' ' || text[pos] == '\n' || text[pos] == '\t' || text[pos] == '\r') {
			pos++
		}
	}

	return blocks
}

// ExtractContentBlocksFromText 从 text block 中尝试提取 content blocks
// 如果 text 包含 JSON 字符串，尝试解析并提取
func ExtractContentBlocksFromText(text string) []repos.ContentBlock {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	// 如果 text 以 { 或 [ 开头，可能是 JSON
	if len(text) > 0 && (text[0] == '{' || text[0] == '[') {
		// 首先尝试修复不完整的 JSON
		repairedJSON, repaired := TryRepairIncompleteJSON(text)
		if repaired {
			// 尝试解析为完整的消息对象
			var aiMessage struct {
				Role    string               `json:"role"`
				Content []repos.ContentBlock `json:"content"`
			}
			if err := json.Unmarshal([]byte(repairedJSON), &aiMessage); err == nil {
				// 如果是完整的消息对象，返回 content（确保是空数组而不是 nil）
				if aiMessage.Content == nil {
					return []repos.ContentBlock{}
				}
				return aiMessage.Content
			}

			// 尝试解析为 ContentBlock 数组
			var blocks []repos.ContentBlock
			if err := json.Unmarshal([]byte(repairedJSON), &blocks); err == nil && len(blocks) > 0 {
				return blocks
			}
		}

		// 如果修复后仍然无法解析，尝试提取部分完整的 blocks
		partialBlocks := extractPartialContentBlocks(text)
		if len(partialBlocks) > 0 {
			return partialBlocks
		}
	}

	return nil
}
