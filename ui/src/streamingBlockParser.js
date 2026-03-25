/**
 * 流式 Block 解析器
 * 用于增量解析流式 JSON 并检测完整的 ContentBlock
 * 设计为可插拔模块，便于后续修改或回退
 */

/**
 * 尝试从累积的 JSON 字符串中提取文本内容（用于流式显示）
 * 使用正则表达式提取部分文本，即使 JSON 还不完整也能显示文本内容
 * 注意：这个方法提取的是 JSON 字符串中 text 字段的原始值（可能包含转义字符）
 * @param {string} accumulatedJson - 累积的 JSON 字符串
 * @returns {string | null} - 提取的文本内容（已解码转义字符），如果没有则返回 null
 */
function extractPartialText(accumulatedJson) {
  if (!accumulatedJson || !accumulatedJson.trim()) {
    return null
  }

  // 尝试从 JSON 字符串中提取文本内容
  // 匹配格式: "text": "文本内容" 或 "text":"文本内容"
  // 需要找到最后一个 text 字段（因为可能有多个 block）
  // 注意：需要处理转义字符，如 \", \\, \n 等

  // 使用全局匹配找到所有 text 字段
  // 匹配模式：找到 "text": " 之后的内容，直到遇到未转义的引号
  // 但这个正则无法完美处理所有情况，我们需要一个更智能的方法

  // 尝试找到最后一个 "text" 字段的位置
  const textFieldPattern = /"text"\s*:\s*"/
  const lastTextFieldMatch = [...accumulatedJson.matchAll(new RegExp(textFieldPattern, 'g'))].pop()

  if (!lastTextFieldMatch) {
    return null
  }

  // 从 "text": " 之后开始提取文本内容
  const startPos = lastTextFieldMatch.index + lastTextFieldMatch[0].length
  let extractedText = ''
  let i = startPos
  let escapeNext = false

  // 手动解析 JSON 字符串，处理转义字符
  while (i < accumulatedJson.length) {
    const char = accumulatedJson[i]

    if (escapeNext) {
      // 处理转义字符
      if (char === 'n') {
        extractedText += '\n'
      } else if (char === 'r') {
        extractedText += '\r'
      } else if (char === 't') {
        extractedText += '\t'
      } else if (char === '\\') {
        extractedText += '\\'
      } else if (char === '"') {
        extractedText += '"'
      } else {
        extractedText += char
      }
      escapeNext = false
      i++
      continue
    }

    if (char === '\\') {
      escapeNext = true
      i++
      continue
    }

    if (char === '"') {
      // 遇到未转义的引号，字符串结束
      break
    }

    extractedText += char
    i++
  }

  return extractedText || null
}

/**
 * 尝试从累积的 JSON 字符串中提取已完整的 blocks
 * 支持两种模式：
 * 1. 完整解析：当 JSON 完整时提取所有 blocks
 * 2. 部分提取：当 JSON 不完整时，尝试提取文本内容用于流式显示
 * @param {string} accumulatedJson - 累积的 JSON 字符串
 * @returns {{blocks: Array, remainingJson: string, hasCompleteBlocks: boolean, partialText: string | null}} - 解析结果
 */
export function extractCompleteBlocks(accumulatedJson) {
  const result = {
    blocks: [],
    remainingJson: '',
    hasCompleteBlocks: false,
    partialText: null
  }

  if (!accumulatedJson || !accumulatedJson.trim()) {
    return result
  }

  const trimmed = accumulatedJson.trim()

  // 首先尝试解析完整的 JSON
  try {
    const parsed = JSON.parse(trimmed)

    // 如果解析成功，提取 contentBlocks
    let contentBlocks = null

    if (parsed && typeof parsed === 'object') {
      // 格式 1: {"role":"assistant","content":[...]}
      if (parsed.role === 'assistant' && Array.isArray(parsed.content)) {
        contentBlocks = parsed.content
      }
      // 格式 2: 直接是 ContentBlock[] 数组
      else if (Array.isArray(parsed)) {
        contentBlocks = parsed
      }
      // 格式 3: 其他对象，尝试提取 content 字段
      else if (Array.isArray(parsed.content)) {
        contentBlocks = parsed.content
      }
    }

    if (contentBlocks && contentBlocks.length > 0) {
      result.blocks = contentBlocks
      result.remainingJson = ''
      result.hasCompleteBlocks = true
      return result
    }
  } catch (e) {
    // JSON 解析失败，说明还不完整
    // 尝试提取部分文本内容用于流式显示
    const partialText = extractPartialText(trimmed)
    if (partialText) {
      result.partialText = partialText
    }
    result.remainingJson = accumulatedJson
    return result
  }

  // 如果解析成功但没有找到 blocks，保留原始字符串
  result.remainingJson = accumulatedJson
  return result
}


/**
 * 创建流式 Block 解析器实例
 * @returns {StreamingBlockParser} - 解析器实例
 */
export function createStreamingBlockParser() {
  let accumulatedJson = ''
  const blocksState = [] // 存储已确定的完整 blocks
  let streamingTextBlock = null // 当前正在流式输出的文本 block
  let lastExtractedTextLength = 0 // 记录上次提取的文本长度，用于检测新内容

  /**
   * 添加新的流式内容
   * @param {string} chunk - 新的内容片段
   * @returns {{completeBlocks: Array, currentBlocks: Array, hasProgress: boolean}} - 解析结果
   */
  function addChunk(chunk) {
    if (!chunk) {
      return {
        completeBlocks: [],
        currentBlocks: getCurrentBlocks(),
        hasProgress: false
      }
    }

    // 累积新的内容
    accumulatedJson += chunk

    // 尝试提取完整的 blocks
    const extracted = extractCompleteBlocks(accumulatedJson)

    if (extracted.hasCompleteBlocks && extracted.blocks.length > 0) {
      // 有新完整的 blocks
      const newBlocks = extracted.blocks
      blocksState.push(...newBlocks)
      accumulatedJson = extracted.remainingJson
      streamingTextBlock = null // 清除流式文本 block
      lastExtractedTextLength = 0 // 重置

      return {
        completeBlocks: newBlocks,
        currentBlocks: getCurrentBlocks(),
        hasProgress: true
      }
    } else if (extracted.partialText !== null) {
      // 有部分文本内容可以流式显示
      // 检查文本是否比上次提取的更长（说明有新内容追加）
      if (extracted.partialText.length > lastExtractedTextLength) {
        // 检查是否已经有文本 block 在流式输出
        if (streamingTextBlock) {
          // 更新现有的流式文本 block（追加新内容）
          streamingTextBlock.text = extracted.partialText
        } else {
          // 检查 blocksState 中最后一个 block 是否是不完整的文本 block
          const lastBlock = blocksState[blocksState.length - 1]
          if (lastBlock && lastBlock.type === 'text' && !lastBlock.complete) {
            // 更新现有的文本 block
            lastBlock.text = extracted.partialText
          } else {
            // 创建新的流式文本 block
            streamingTextBlock = {
              type: 'text',
              text: extracted.partialText,
              complete: false // 标记为未完成
            }
          }
        }
        lastExtractedTextLength = extracted.partialText.length
      }

      return {
        completeBlocks: [],
        currentBlocks: getCurrentBlocks(),
        hasProgress: true
      }
    } else {
      // 没有新完整的 blocks，也没有部分文本
      return {
        completeBlocks: [],
        currentBlocks: getCurrentBlocks(),
        hasProgress: accumulatedJson.trim().length > 0
      }
    }
  }

  /**
   * 获取当前所有 blocks（包括流式文本 block 或 thinking block）
   * @returns {Array} - 当前 blocks 数组
   */
  function getCurrentBlocks() {
    const result = [...blocksState]

    // 如果有流式文本 block，添加到结果中
    if (streamingTextBlock) {
      result.push(streamingTextBlock)
    }
    // 如果没有流式文本 block 但还有未完成的 JSON，添加一个 thinking block
    else if (accumulatedJson.trim()) {
      result.push({
        type: 'thinking',
        text: '思考中...'
      })
    }

    return result
  }

  /**
   * 获取原始累积的 JSON（用于最终解析）
   * @returns {string} - 累积的 JSON 字符串
   */
  function getRawContent() {
    return accumulatedJson
  }

  /**
   * 最终完成，返回所有 blocks
   * @param {string} finalJson - 最终的完整 JSON（可选，如果提供则使用它）
   * @returns {Array} - 所有完整的 blocks
   */
  function finalize(finalJson) {
    if (finalJson) {
      accumulatedJson = finalJson
    }

    // 最后一次尝试提取完整的 blocks
    const extracted = extractCompleteBlocks(accumulatedJson)
    if (extracted.hasCompleteBlocks && extracted.blocks.length > 0) {
      // 如果有完整的 blocks，使用它们（替换掉流式文本 block）
      blocksState.push(...extracted.blocks)
      streamingTextBlock = null
    } else if (streamingTextBlock) {
      // 如果没有完整解析，但还有流式文本 block，标记为完成
      streamingTextBlock.complete = true
      blocksState.push(streamingTextBlock)
      streamingTextBlock = null
    }

    return blocksState
  }

  /**
   * 重置解析器
   */
  function reset() {
    accumulatedJson = ''
    blocksState.length = 0
    streamingTextBlock = null
    lastExtractedTextLength = 0
  }

  return {
    addChunk,
    getCurrentBlocks,
    getRawContent,
    finalize,
    reset
  }
}

