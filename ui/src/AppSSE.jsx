import { useState, useEffect, useRef, useCallback } from 'react'
import { Layout, Radio, Input, Button, Card, Badge, Space, Typography, message as antdMessage, Spin, Checkbox, Select, Flex, Alert } from 'antd'
import { SendOutlined, ReloadOutlined, PlusOutlined, CloseOutlined, SyncOutlined } from '@ant-design/icons'
import { formatOptions } from './formatOptions'
import { createStreamingBlockParser } from './streamingBlockParser'
import { getSSEUrl } from './utils/url'
import { renderContentBlocks } from './utils/contentBlockRenderer'
import { useImageUpload } from './hooks/useImageUpload'
import './App.css'
import './AppSSE.css'

const { Header, Content, Sider } = Layout
const { TextArea } = Input
const { Title, Text } = Typography

// Style 选项数据
const styleOptions = [
  { value: 'film', label: 'Film' },
  { value: 'illustration', label: 'Illustration' },
  { value: '2d_japanese', label: '2D Japanese' },
  { value: '3d_semi_realistic', label: 'Game CG' },
  { value: '3d_cartoon', label: 'Cartoon' },
  { value: 'cyberpunk', label: 'Cyberpunk' },
  { value: 'comic_art', label: 'Comic Art' },
  { value: 'claymation', label: 'Claymation' },
  { value: 'minimal_oil_painting', label: 'Oil Painting' },
]

// 思考中的三个点动画组件
const ThinkingDots = ({ style }) => {
  return (
    <span
      className="thinking-dots"
      style={style}
    >
      <span className="thinking-dot">.</span>
      <span className="thinking-dot">.</span>
      <span className="thinking-dot">.</span>
    </span>
  )
}

// ChoiceBlock 组件
const ChoiceBlockComponent = ({
  block,
  blockIdx,
  msgIndex,
  selectedValues,
  onSelectionChange,
  isComplete
}) => {
  // 单选模式：处理 Radio.Group 的 onChange
  const handleRadioChange = (e) => {
    onSelectionChange?.(msgIndex, blockIdx, [e.target.value])
  }

  // 多选模式：处理 Checkbox 的 onChange
  const handleCheckboxChange = (value, checked) => {
    const newSelected = checked
      ? [...selectedValues, value]
      : selectedValues.filter(v => v !== value)
    onSelectionChange?.(msgIndex, blockIdx, newSelected)
  }

  return (
    <div style={{ marginTop: '8px' }}>
      {block.title && (
        <div style={{ marginBottom: '8px', fontWeight: 500, fontSize: '14px' }}>
          {block.title}
          {isComplete && <span style={{ marginLeft: '8px', color: '#52c41a' }}>✓</span>}
        </div>
      )}
      {block.multiple ? (
        // 多选模式：使用 Checkbox
        <Space direction="vertical" style={{ width: '100%' }}>
          {block.options?.map((option, optIdx) => (
            <Checkbox
              key={optIdx}
              checked={selectedValues.includes(option.value)}
              onChange={(e) => handleCheckboxChange(option.value, e.target.checked)}
            >
              {option.label}
            </Checkbox>
          ))}
        </Space>
      ) : (
        // 单选模式：使用 Radio.Group
        <Radio.Group
          value={selectedValues[0] || undefined}
          onChange={handleRadioChange}
        >
          <Space direction="vertical" style={{ width: '100%' }}>
            {block.options?.map((option, optIdx) => (
              <Radio key={optIdx} value={option.value}>
                {option.label}
              </Radio>
            ))}
          </Space>
        </Radio.Group>
      )}
    </div>
  )
}

function AppSSE() {
  const [messages, setMessages] = useState([])
  const [inputValue, setInputValue] = useState('')
  const [isConnected, setIsConnected] = useState(false)
  const [isConnecting, setIsConnecting] = useState(false)
  const [selectedOption, setSelectedOption] = useState('Filmline')
  const [brand, setBrand] = useState('')
  const [product, setProduct] = useState('')
  const [sellingPoint, setSellingPoint] = useState('')
  const [creativeIdea, setCreativeIdea] = useState('')
  const [slogan, setSlogan] = useState('')
  const [language, setLanguage] = useState('English')
  const [aspectRatio, setAspectRatio] = useState('9:16')
  const [style, setStyle] = useState('')
  const [sessionId, setSessionId] = useState('')
  const [isLoadingHistory, setIsLoadingHistory] = useState(false)
  // 业务字段：用户 ID（从 localStorage 或生成）
  const [userId, setUserId] = useState(() => {
    // 从 localStorage 读取或生成新的 user_id
    const stored = localStorage.getItem('chat_user_id')
    if (stored) return stored
    const newUserId = `user_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`
    localStorage.setItem('chat_user_id', newUserId)
    return newUserId
  })
  // 按消息索引管理 ChoiceBlock 的选择状态：{ msgIndex: { blockIdx: [selectedValues] } }
  const [messageChoiceSelections, setMessageChoiceSelections] = useState({})
  // 跟踪已提交的选择：{ msgIndex: { blockIdx: true } }，表示该选择已被提交
  const [submittedChoices, setSubmittedChoices] = useState({})

  // 使用自定义 Hook 管理图片上传
  // 左侧栏的图片上传（显示成功消息）
  const {
    images: sidebarImages,
    fileInputRef: sidebarFileInputRef,
    handleFileSelect: handleSidebarFileSelect,
    handleRemoveImage: handleRemoveSidebarImage,
    setImages: setSidebarImages
  } = useImageUpload({ showSuccessMessage: true })

  // 右侧输入框的图片上传（不显示成功消息）
  const {
    images: uploadedImages,
    fileInputRef,
    handleFileSelect,
    handleRemoveImage,
    clearImages: clearUploadedImages
  } = useImageUpload({ showSuccessMessage: false })

  // Action 按钮的 Alert 显示状态
  const [showActionAlert, setShowActionAlert] = useState(false)
  const sessionIdRef = useRef('')
  const messagesEndRef = useRef(null)
  const isConnectingRef = useRef(false)
  const isConnectedRef = useRef(false)
  const connectRef = useRef(null) // 存储 connectSSE 函数引用
  const activeReadersRef = useRef(new Set()) // 存储所有活跃的 reader，用于取消连接
  const streamingParserRef = useRef(null) // 流式 block 解析器引用

  // 发送 POST 请求的通用函数
  const sendPostRequest = useCallback(async (url, body, options = {}) => {
    const defaultHeaders = {
      'Content-Type': 'application/json',
    }

    const headers = { ...defaultHeaders, ...options.headers }

    // 序列化请求体
    const bodyStr = JSON.stringify(body)
    console.log('sendPostRequest - 发送请求:', {
      url,
      method: 'POST',
      headers: Object.keys(headers),
      bodySize: bodyStr.length,
      bodyPreview: bodyStr.substring(0, 200)
    })

    try {
      const response = await fetch(url, {
        method: 'POST',
        headers,
        body: bodyStr,
      })

      console.log('sendPostRequest - 收到响应:', {
        status: response.status,
        statusText: response.statusText,
        ok: response.ok,
        contentType: response.headers.get('content-type')
      })

      if (!response.ok) {
        const errorText = await response.text().catch(() => '无法读取错误信息')
        console.error('sendPostRequest - 响应错误:', errorText)
        throw new Error(`HTTP error! status: ${response.status}, message: ${errorText.substring(0, 200)}`)
      }

      return response
    } catch (error) {
      console.error('sendPostRequest - 请求失败:', {
        name: error.name,
        message: error.message,
        url
      })
      throw error
    }
  }, [])

  // 处理接收到的消息 - 使用 useCallback 确保总是使用最新的状态
  const handleMessage = useCallback((data) => {
    console.log('handleMessage 被调用，消息类型:', data.type, '数据:', data)
    // 确保 type 是字符串并去除前后空格
    const messageType = data.type != null ? String(data.type).trim() : ''
    console.log('处理后的消息类型:', messageType)
    switch (messageType) {
      case 'session_id':
        // 收到会话 ID
        if (data.session_id && data.session_id !== sessionIdRef.current) {
          sessionIdRef.current = data.session_id
          sessionStorage.setItem('chat_session_id', data.session_id)
          setSessionId(data.session_id)
          console.log('会话 ID 已保存:', data.session_id)
        }
        break
      case 'history':
        // 收到历史消息（后端统一发送）
        console.log('收到历史消息，数量:', data.messages?.length || 0)
        if (data.messages && Array.isArray(data.messages) && data.messages.length > 0) {
          console.log('开始转换历史消息，原始数据:', data.messages)

          // 转换历史消息格式
          const historyMessages = data.messages
            .filter(msg => {
              // 过滤掉 system 消息（通常不需要显示）
              return msg.role !== 'system'
            })
            .flatMap((msg, idx) => {
              console.log(`转换历史消息 ${idx}:`, msg)

              const results = []

              // 1. 如果是 assistant 消息且包含工具调用，合成"正在调用工具"的系统消息
              if (msg.role === 'assistant' && msg.tool_calls && Array.isArray(msg.tool_calls) && msg.tool_calls.length > 0) {
                msg.tool_calls.forEach(tc => {
                  results.push({
                    role: 'system',
                    content: `🔧 正在调用工具: ${tc.function?.name || '未知工具'}`,
                    complete: true
                  })
                })
              }

              // 2. 转换当前消息内容
              let contentBlocks = []
              let renderedContent = ''

              if (msg.content && Array.isArray(msg.content)) {
                // 如果已经是数组，直接使用
                contentBlocks = msg.content
                renderedContent = renderContentBlocks(contentBlocks)
              } else if (msg.content && typeof msg.content === 'string') {
                // 如果是字符串，尝试解析为 JSON 数组（后端可能将 ContentBlock 数组序列化为 JSON 字符串）
                try {
                  const parsed = JSON.parse(msg.content)
                  if (Array.isArray(parsed)) {
                    contentBlocks = parsed
                    renderedContent = renderContentBlocks(contentBlocks)
                  } else {
                    // 解析后不是数组，作为纯文本处理
                    renderedContent = msg.content
                  }
                } catch (e) {
                  // 解析失败，作为纯文本处理
                  renderedContent = msg.content
                }
              } else {
                renderedContent = String(msg.content || '')
              }

              let role = msg.role
              let content = renderedContent

              // 3. 如果是 tool 角色，转换为 system 角色并使用可折叠形式
              if (role === 'tool') {
                role = 'system'
                // 使用 collapse block 来显示工具执行结果，默认折叠
                contentBlocks = [
                  {
                    type: 'collapse',
                    summary: '✅ 工具执行完成',
                    content: [{ type: 'text', text: renderedContent }]
                  }
                ]
                content = `✅ 工具执行完成\n${renderedContent}`
              }

              // 4. 添加主消息（只有当有内容时才添加，避免显示空消息）
              // 如果消息只有工具调用但没有文本内容，则不需要添加主消息（工具调用已通过系统消息显示）
              const hasContent = content && content.trim().length > 0
              // 过滤掉空的 contentBlocks（text 类型且内容为空或只有空格）
              const validContentBlocks = contentBlocks.filter(block => {
                if (block.type === 'text' && (!block.text || block.text.trim().length === 0)) {
                  return false
                }
                return true
              })
              const hasContentBlocks = validContentBlocks && validContentBlocks.length > 0

              // 只有当有实际内容时才添加主消息
              // 注意：tool 角色的消息已经转换为 system 并添加了内容，所以会正常显示
              if (hasContent || hasContentBlocks) {
                results.push({
                  role: role,
                  content: content,
                  contentBlocks: validContentBlocks.length > 0 ? validContentBlocks : (hasContent ? [{ type: 'text', text: content }] : []),
                  complete: true
                })
              }

              return results
            })

          console.log('转换后的历史消息:', historyMessages)

          // 设置历史消息
          setMessages(historyMessages)
          setIsLoadingHistory(false)
        } else {
          setIsLoadingHistory(false)
        }
        break
      case 'content':
        // 流式内容，使用流式解析器边解析边显示
        console.log('✅ 收到 content 消息，完整数据:', data)
        console.log('✅ content 值:', data.content, '类型:', typeof data.content, '长度:', data.content?.length)

        // 确保 content 是字符串，如果是 null 或 undefined 则转换为空字符串
        const contentText = (data.content != null && data.content !== undefined) ? String(data.content) : ''

        // 确保解析器已初始化
        if (!streamingParserRef.current) {
          streamingParserRef.current = createStreamingBlockParser()
        }

        // 添加新的 chunk 到解析器
        const parseResult = streamingParserRef.current.addChunk(contentText)

        setMessages(prev => {
          // 移除"正在思考"消息（如果存在）
          const filteredPrev = prev.filter(msg => msg.role !== 'thinking')

          const lastMessage = filteredPrev[filteredPrev.length - 1]

          let newMessages
          if (lastMessage && lastMessage.role === 'assistant' && !lastMessage.complete) {
            // 更新现有消息，使用解析器返回的 blocks
            newMessages = [
              ...filteredPrev.slice(0, -1),
              {
                ...lastMessage,
                contentBlocks: parseResult.currentBlocks, // 使用解析器返回的 blocks（包括 thinking）
                rawContent: streamingParserRef.current.getRawContent(), // 保存原始内容用于最终解析
                complete: false
              }
            ]
          } else {
            // 创建新消息
            newMessages = [
              ...filteredPrev,
              {
                role: 'assistant',
                contentBlocks: parseResult.currentBlocks, // 使用解析器返回的 blocks（包括 thinking）
                rawContent: streamingParserRef.current.getRawContent(), // 保存原始内容用于最终解析
                complete: false
              }
            ]
          }

          return newMessages
        })
        break
      case 'tool_call':
        setMessages(prev => [
          ...prev,
          { role: 'system', content: `🔧 正在调用工具: ${data.tool_call?.function?.name || '未知工具'}` }
        ])
        break
      case 'tool_result':
        if (data.tool_call?.function?.name == 'GetUserInputTool') {
          try {
            // 解析 content，可能是 JSON 字符串或对象
            let contentData = data.content

            if (typeof data.content === 'string') {
              try {
                contentData = JSON.parse(data.content)
              } catch (parseError) {
                if (data.content.startsWith('{') || data.content.startsWith('[')) {
                  const cleaned = data.content.trim()
                  try {
                    contentData = JSON.parse(cleaned)
                  } catch (e2) {
                    contentData = null
                  }
                } else {
                  contentData = data.content
                }
              }
            } else if (typeof data.content === 'object' && data.content !== null) {
              contentData = data.content
            }

            if (!contentData || typeof contentData !== 'object') {
              break
            }

            // 更新所有字段
            if (contentData?.formula) {
              const formulaValue = contentData.formula
              const optionExists = formatOptions.some(opt => opt.value === formulaValue)
              if (optionExists) {
                setSelectedOption(formulaValue)
              }
            }
            if (contentData?.brand !== undefined) {
              setBrand(contentData.brand || '')
            }
            if (contentData?.product !== undefined) {
              setProduct(contentData.product || '')
            }
            if (contentData?.selling_point !== undefined) {
              setSellingPoint(contentData.selling_point || '')
            }
            if (contentData?.creative_idea !== undefined) {
              setCreativeIdea(contentData.creative_idea || '')
            }
            if (contentData?.slogan !== undefined) {
              setSlogan(contentData.slogan || '')
            }

            const langValue = contentData?.language
            if (langValue !== undefined && langValue !== null && langValue !== '') {
              const langStr = String(langValue).trim()
              if (langStr) {
                setLanguage(langStr)
              }
            }

            const aspectValue = contentData?.aspect_ratio
            if (aspectValue !== undefined && aspectValue !== null && aspectValue !== '') {
              const aspectStr = String(aspectValue).trim()
              if (aspectStr) {
                setAspectRatio(aspectStr)
              }
            }

            const styleValue = contentData?.style
            if (styleValue !== undefined && styleValue !== null && styleValue !== '') {
              const styleStr = String(styleValue).trim()
              const styleExists = styleOptions.some(opt => opt.value === styleStr)
              if (styleExists) {
                setStyle(styleStr)
              }
            }

            // 处理 product_images
            if (contentData?.product_images && Array.isArray(contentData.product_images)) {
              // 将 product_images 转换为 sidebarImages 格式
              const images = contentData.product_images.map((img, index) => ({
                id: `loaded_${Date.now()}_${index}`,
                file: new File([], img.filename || `image_${index}.jpg`), // 创建一个虚拟 File 对象
                preview: img.thumbnail_url || img.url || '',
                url: img.url || '',
                thumbnail_url: img.thumbnail_url || '',
                uploading: false
              }))

              // 更新左侧栏的图片列表（保留已存在的，添加新的）
              setSidebarImages(prev => {
                // 合并现有图片和新图片，避免重复
                const existingUrls = new Set(prev.map(img => img.url).filter(Boolean))
                const newImages = images.filter(img => img.url && !existingUrls.has(img.url))
                return [...prev, ...newImages]
              })
            }
          } catch (error) {
            console.error('解析 GetUserInputTool 结果失败:', error)
          }
        }
        // 使用 contentBlocks 来显示可折叠的工具执行结果
        const toolResultBlocks = data.content
          ? [
            {
              type: 'collapse',
              summary: '✅ 工具执行完成',
              content: [{ type: 'text', text: data.content }]
            }
          ]
          : [
            {
              type: 'text',
              text: '✅ 工具执行完成'
            }
          ]

        setMessages(prev => [
          ...prev,
          {
            role: 'system',
            content: data.content
              ? `✅ 工具执行完成\n${data.content}`
              : '✅ 工具执行完成',
            contentBlocks: toolResultBlocks,
          },
        ])
        break
      case 'done':
        // 标记当前助手消息为完成，使用解析器最终解析
        console.log('收到 done 事件，开始最终解析')
        setMessages(prev => {
          const lastMessage = prev[prev.length - 1]
          console.log('done 事件处理 - lastMessage:', lastMessage)

          if (lastMessage && lastMessage.role === 'assistant') {
            // 使用解析器进行最终解析
            let finalContentBlocks = lastMessage.contentBlocks || []
            console.log('done 事件处理 - 当前 contentBlocks:', finalContentBlocks)

            if (streamingParserRef.current) {
              const rawContent = streamingParserRef.current.getRawContent()
              console.log('done 事件处理 - rawContent 长度:', rawContent?.length)

              if (rawContent) {
                // 最终解析，获取所有完整的 blocks
                const finalizedBlocks = streamingParserRef.current.finalize(rawContent)
                console.log('done 事件处理 - finalizedBlocks:', finalizedBlocks)

                if (finalizedBlocks && finalizedBlocks.length > 0) {
                  finalContentBlocks = finalizedBlocks
                } else if (finalContentBlocks.length === 0) {
                  // 如果解析失败且没有现有 blocks，尝试从 rawContent 提取文本
                  // 这可能是流提前结束导致 JSON 不完整的情况
                  const textContent = rawContent.trim()
                  if (textContent) {
                    console.log('done 事件处理 - 使用 rawContent 作为文本内容')
                    finalContentBlocks = [{ type: 'text', text: textContent }]
                  }
                }
              } else if (finalContentBlocks.length === 0) {
                // 如果没有 rawContent 且没有 blocks，检查是否有其他内容
                console.log('done 事件处理 - 警告: 没有 rawContent 且没有 contentBlocks')
              }

              // 重置解析器，为下次消息做准备
              streamingParserRef.current.reset()
              streamingParserRef.current = null
            } else {
              // 如果没有解析器，使用旧的解析逻辑（向后兼容）
              const rawContent = lastMessage.rawContent || lastMessage.content
              console.log('done 事件处理 - 没有解析器，使用 rawContent:', rawContent?.substring(0, 100))

              let contentBlocks = null
              try {
                const messageObj = JSON.parse(rawContent)
                if (messageObj && typeof messageObj === 'object') {
                  if (messageObj.role === 'assistant' && Array.isArray(messageObj.content)) {
                    contentBlocks = messageObj.content
                  } else if (Array.isArray(messageObj)) {
                    contentBlocks = messageObj
                  } else if (Array.isArray(messageObj.content)) {
                    contentBlocks = messageObj.content
                  }
                }
              } catch (e) {
                // 解析失败，可能是流提前结束导致 JSON 不完整
                console.log('done 事件处理 - JSON 解析失败，尝试使用原始内容作为文本:', e.message)
                // 如果解析失败，尝试将 rawContent 作为纯文本
                if (rawContent && typeof rawContent === 'string' && rawContent.trim()) {
                  contentBlocks = [{ type: 'text', text: rawContent.trim() }]
                }
              }
              if (contentBlocks) {
                finalContentBlocks = contentBlocks
              } else if (finalContentBlocks.length === 0 && rawContent && typeof rawContent === 'string' && rawContent.trim()) {
                // 如果都没有，至少显示原始文本内容
                console.log('done 事件处理 - 使用 rawContent 作为文本内容（fallback）')
                finalContentBlocks = [{ type: 'text', text: rawContent.trim() }]
              }
            }

            // 移除 thinking blocks
            finalContentBlocks = finalContentBlocks.filter(block => block.type !== 'thinking')
            console.log('done 事件处理 - 最终 contentBlocks:', finalContentBlocks)

            // 检测是否有 trigger block，如果有则自动触发 Action Alert
            const hasStartProductionTrigger = finalContentBlocks.some(
              block => block.type === 'trigger' && block.action === 'start_production'
            )
            if (hasStartProductionTrigger) {
              console.log('done 事件处理 - 检测到 start_production trigger，自动触发 Action Alert')
              setTimeout(() => {
                setShowActionAlert(true)
              }, 300)
            }

            const renderedContent = renderContentBlocks(finalContentBlocks)
            console.log('done 事件处理 - 渲染后的 content:', renderedContent?.substring(0, 100))

            return [
              ...prev.slice(0, -1),
              {
                ...lastMessage,
                content: renderedContent,
                contentBlocks: finalContentBlocks,
                complete: true
              }
            ]
          }
          // 重置解析器
          if (streamingParserRef.current) {
            streamingParserRef.current.reset()
            streamingParserRef.current = null
          }
          return prev
        })
        break
      case 'error':
        // 移除"正在思考"消息（如果存在），然后添加错误消息
        console.log('Processing error message:', data)
        console.log('Error content:', data.error)
        setMessages(prev => {
          const filteredPrev = prev.filter(msg => msg.role !== 'thinking')
          return [
            ...filteredPrev,
            { role: 'error', content: `❌ 错误: ${data.error}` }
          ]
        })
        antdMessage.error(`错误: ${data.error}`)
        break
      default:
        console.log('未知消息类型:', data)
        console.log('消息类型值:', data.type, '类型:', typeof data.type)
        // 如果 type 是 'error' 但没有匹配到 case，可能是类型不匹配
        const dataType = data.type != null ? String(data.type).trim() : ''
        if (dataType === 'error' || data.error) {
          console.warn('检测到错误消息但未匹配到 error case，尝试手动处理')
          setMessages(prev => {
            const filteredPrev = prev.filter(msg => msg.role !== 'thinking')
            return [
              ...filteredPrev,
              { role: 'error', content: `❌ 错误: ${data.error || '未知错误'}` }
            ]
          })
          antdMessage.error(`错误: ${data.error || '未知错误'}`)
        }
    }
  }, []) // 空依赖数组，因为所有状态更新都使用函数式更新

  // 处理 SSE 流的通用函数
  const processSSEStream = useCallback(async (reader, isCancelledRef = { current: false }) => {
    const decoder = new TextDecoder('utf-8')
    let buffer = ''

    console.log('开始读取 SSE 消息流...')
    // 注意：这个循环会一直运行，直到连接关闭
    while (true) {
      const { done, value } = await reader.read()

      if (done) {
        console.log('SSE 流读取完成 (done=true)')
        break
      }

      if (isCancelledRef.current) {
        console.log('SSE 连接已取消')
        break
      }

      const chunk = decoder.decode(value, { stream: true })
      buffer += chunk

      // 按双换行符分割消息（SSE 标准格式）
      let lines = buffer.split('\n\n')

      // 最后一行可能不完整，保留在 buffer
      buffer = lines.pop() || ''

      for (const line of lines) {
        // 忽略注释（心跳消息）和空行
        // SSE 标准：以 : 开头的行是注释，应该被忽略
        if (line.trim() === '' || line.startsWith(':')) {
          // 心跳消息或注释，静默忽略
          continue
        }

        // 处理 SSE 消息格式，支持多行 data 字段
        // SSE 标准格式: data: line1\ndata: line2\n\n
        const dataLines = []

        for (const msgLine of line.split('\n')) {
          if (msgLine.startsWith('data: ')) {
            dataLines.push(msgLine.replace(/^data: /, ''))
          }
        }

        // 合并所有 data 行（SSE 标准：多个 data 行会被合并，用 \n 分隔）
        const jsonStr = dataLines.join('\n')

        if (jsonStr.trim() === '') {
          continue // 忽略空的数据消息
        }

        try {
          const data = JSON.parse(jsonStr)
          console.log('SSE message received:', data)
          console.log('Message type:', data.type, '类型:', typeof data.type)
          if (data.content) {
            console.log('Message content length:', data.content.length)
          }
          if (data.type === 'error') {
            console.log('Error message detected:', data.error)
          }
          // 确保调用 handleMessage
          handleMessage(data)
        } catch (jsonError) {
          console.error('Error parsing SSE JSON:', jsonError)
          console.error('Invalid JSON string:', jsonStr)
          console.error('Full message block:', line)
        }
      }
    }
  }, [handleMessage])

  // 初始化 session - 发送一个空的 POST 请求来建立新的 session
  // 注意：SSE 每次请求都是独立的流式响应，不存在持久连接
  // 这个函数的作用是：
  // 1. 获取新的 session_id（如果提供了旧的 session_id，会尝试恢复）
  // 2. 接收欢迎语
  // 3. 响应完成后连接会关闭，后续的 sendMessage 都是新的独立请求
  const connect = useCallback(async () => {
    // 如果正在连接，不重复连接
    if (isConnectingRef.current) {
      return
    }

    // 在建立新连接前，先取消所有旧的连接
    if (activeReadersRef.current.size > 0) {
      console.log(`connect - 取消 ${activeReadersRef.current.size} 个旧的 SSE 连接`)
      const readersToCancel = Array.from(activeReadersRef.current)
      activeReadersRef.current.clear()
      readersToCancel.forEach(reader => {
        reader.cancel().catch(err => {
          console.log('取消旧 reader 时出错（可能已关闭）:', err)
        })
      })
    }

    isConnectingRef.current = true
    setIsConnecting(true)
    let isCancelled = false

    // 获取 SSE URL
    const sseUrl = getSSEUrl(sessionIdRef.current)

    console.log('正在连接 SSE，session_id:', sessionIdRef.current || '无')
    console.log('SSE URL:', sseUrl)

    try {
      console.log('开始发送 fetch 请求...')

      const response = await sendPostRequest(
        sseUrl,
        {
          type: 'message',
          content: "",
          user_id: userId,
          user_input: {}
        },
        {
          headers: {
            'Accept': 'text/event-stream',
            'Cache-Control': 'no-cache'
          }
          // 注意: 当服务器使用 Access-Control-Allow-Origin: * 时，不能使用 credentials: 'include'
          // 如果需要传递 cookies，服务器需要设置具体的源地址而不是通配符
        }
      )

      console.log('Fetch 响应状态:', response.status, response.statusText)
      console.log('响应头:', {
        'content-type': response.headers.get('content-type'),
        'cache-control': response.headers.get('cache-control'),
        'connection': response.headers.get('connection')
      })

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`)
      }

      // 确保响应是流式的
      if (!response.body) {
        throw new Error('ReadableStream not supported')
      }

      console.log('响应体是流式的，开始读取...')

      // 连接成功，设置状态
      console.log('SSE 连接已建立')
      isConnectedRef.current = true
      setIsConnected(true)
      isConnectingRef.current = false
      antdMessage.success('已连接到服务器')

      // 使用 fetch API 读取流式响应
      const reader = response.body.getReader()

      // 将 reader 添加到活跃列表，以便可以取消
      activeReadersRef.current.add(reader)

      // 在 reader 完成后从活跃列表移除
      const cleanup = () => {
        activeReadersRef.current.delete(reader)
      }

      // 使用通用函数处理 SSE 流
      // 创建一个 ref 对象来传递 isCancelled 状态
      const isCancelledRef = { current: isCancelled }

      // 在后台处理流（不阻塞，但 await 以便捕获错误）
      try {
        await processSSEStream(reader, isCancelledRef)
          .finally(cleanup)
        console.log('connect - SSE 流处理完成')
      } catch (error) {
        cleanup()
        console.error('connect - 处理 SSE 流时出错:', error)
      }

      // 连接关闭
      // 注意：由于 SSE 每次请求都是独立的流式响应，流处理完成后连接会关闭
      // 但这不影响用户继续输入，所以不将 isConnected 设置为 false
      // 只在真正出错或取消时才禁用输入框
      console.log('connect - SSE 流处理完成，连接已关闭（这是正常的，不影响继续使用）')
      if (!isCancelled) {
        // 不设置 isConnected = false，保持输入框可用
        isConnectingRef.current = false
        setIsConnecting(false)
      }
    } catch (error) {
      console.error('SSE connection error:', error)
      console.error('Error details:', {
        name: error.name,
        message: error.message,
        stack: error.stack,
        url: sseUrl
      })

      // 显示更详细的错误信息
      if (error.name === 'TypeError' && error.message.includes('Failed to fetch')) {
        antdMessage.error(`无法连接到服务器: ${sseUrl}\n请检查后端服务是否启动`)
      } else {
        antdMessage.error(`连接失败: ${error.message}`)
      }

      if (!isCancelled) {
        isConnectedRef.current = false
        setIsConnected(false)
        isConnectingRef.current = false
        setIsConnecting(false)
      }
    }
  }, [handleMessage, sendPostRequest, processSSEStream]) // 依赖 handleMessage, sendPostRequest, processSSEStream


  // 将 connect 存储到 ref 中，供 useEffect 使用
  useEffect(() => {
    connectRef.current = connect
  }, [connect])

  // 初始化：检查 URL 参数，如果有 session_id 则加载历史
  useEffect(() => {
    // 从 URL 查询参数读取 session_id
    const urlParams = new URLSearchParams(window.location.search)
    const urlSessionId = urlParams.get('session_id')

    if (urlSessionId) {
      console.log('从 URL 检测到 session_id:', urlSessionId)
      // 设置 session ID
      sessionIdRef.current = urlSessionId
      setSessionId(urlSessionId)
      sessionStorage.setItem('chat_session_id', urlSessionId)

      // 历史消息将由后端通过 SSE 流发送，不需要前端主动获取
      // 直接连接，后端会在建立连接时自动加载并发送历史消息
      connect()
    } else {
      // 没有 URL 参数，正常连接
      connect()
    }
  }, [connect])

  // 滚动到底部
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages])

  // 发送消息（支持传入可选的内容参数）
  const sendMessage = useCallback(async (contentOverride) => {
    // 确保 contentOverride 是字符串或 undefined，避免传入事件对象
    const messageContent = (typeof contentOverride === 'string' ? contentOverride : undefined) || inputValue.trim()
    const uploadedSuccessImages = uploadedImages.filter(img => img.url && !img.uploading)
    if (!messageContent && uploadedSuccessImages.length === 0) return

    // 重置解析器，开始新的解析会话
    if (streamingParserRef.current) {
      streamingParserRef.current.reset()
    }
    streamingParserRef.current = createStreamingBlockParser()

    // 取消所有活跃的连接，避免资源泄漏
    if (activeReadersRef.current.size > 0) {
      console.log(`取消 ${activeReadersRef.current.size} 个活跃的 SSE 连接`)
      const readersToCancel = Array.from(activeReadersRef.current)
      activeReadersRef.current.clear()
      // 异步取消所有 reader
      readersToCancel.forEach(reader => {
        reader.cancel().catch(err => {
          console.log('取消 reader 时出错（可能已关闭）:', err)
        })
      })
    }

    // 收集所有未提交的 choice 选择
    // 遍历所有消息，找出所有已选择但未提交的 choice blocks
    // 注意：只提取字符串值，确保不包含任何对象引用
    const unsubmittedChoices = []
    const unsubmittedChoiceRefs = [] // 记录选择的位置信息，用于后续标记为已提交

    messages.forEach((msg, msgIndex) => {
      if (msg.role === 'assistant' && msg.contentBlocks && Array.isArray(msg.contentBlocks)) {
        const currentSelections = messageChoiceSelections[msgIndex] || {}
        const submittedForMsg = submittedChoices[msgIndex] || {}

        msg.contentBlocks.forEach((block, blockIdx) => {
          // 只处理 choice 类型的 block，确保 block 是普通对象
          if (block && typeof block === 'object' && block.type === 'choice') {
            // 检查该选择是否已被提交
            if (!submittedForMsg[blockIdx]) {
              const selections = currentSelections[blockIdx] || []
              if (selections.length > 0 && Array.isArray(block.options)) {
                // 获取选中的选项标签
                const selectedLabels = block.options
                  .filter(opt => opt && selections.includes(opt.value))
                  .map(opt => opt.label || '')
                  .filter(Boolean)

                if (selectedLabels.length > 0) {
                  const blockTitle = block.title || ''
                  const choiceText = blockTitle
                    ? `${blockTitle}: ${selectedLabels.join(', ')}`
                    : selectedLabels.join(', ')
                  unsubmittedChoices.push(choiceText)
                  unsubmittedChoiceRefs.push({ msgIndex, blockIdx })
                }
              }
            }
          }
        })
      }
    })

    // 如果有未提交的选择，将它们添加到消息内容中
    let finalMessageContent = messageContent
    if (unsubmittedChoices.length > 0 && !contentOverride) {
      // 只有在不是通过 contentOverride 传入时才自动添加选择
      // 如果用户点击了"提交选择"按钮，contentOverride 会包含选择内容，不需要重复添加
      const choicesText = unsubmittedChoices.join(' | ')
      finalMessageContent = `${messageContent}\n\n[已选择内容：${choicesText}]`
    }

    // 构建 user_input 对象，只包含有值的字段
    const userInput = {}
    if (brand?.trim()) {
      userInput.brand = brand.trim()
    }
    if (product?.trim()) {
      userInput.product = product.trim()
    }
    if (sellingPoint?.trim()) {
      userInput.selling_point = sellingPoint.trim()
    }
    if (creativeIdea?.trim()) {
      userInput.creative_idea = creativeIdea.trim()
    }
    if (slogan?.trim()) {
      userInput.slogan = slogan.trim()
    }
    if (selectedOption) {
      userInput.formula = selectedOption
    }
    if (language) {
      userInput.language = language
    }
    if (aspectRatio) {
      userInput.aspect_ratio = aspectRatio
    }
    if (style) {
      userInput.style = style
    }
    // 将图片添加到 user_input 中
    // 左侧栏的图片（已上传成功的）+ 右侧输入框的图片（已上传成功的）
    const sidebarSuccessImages = sidebarImages.filter(img => img.url && !img.uploading)
    const allSuccessImages = [...sidebarSuccessImages, ...uploadedSuccessImages]

    if (allSuccessImages.length > 0) {
      userInput.product_images = allSuccessImages.map(img => ({
        url: String(img.url || ''),
        thumbnail_url: String(img.thumbnail_url || ''),
        filename: String(img.file?.name || ''),
        type: String(img.file?.type || '')
      }))
    }

    // 构建 message 对象
    // 如果有图片或其他字段，就发送 user_input（即使只有图片也要发送）
    const hasUserInput = Object.keys(userInput).length > 0
    const message = {
      type: 'message',
      content: finalMessageContent || '', // 确保 content 至少是空字符串
      user_id: userId, // 必填：用户 ID
      user_input: hasUserInput ? userInput : undefined
    }

    // 获取 POST URL
    const postUrl = getSSEUrl(sessionIdRef.current)
    console.log('sendMessage - 准备发送消息:', {
      url: postUrl,
      sessionId: sessionIdRef.current,
      messageType: message.type,
      contentLength: message.content?.length,
      hasUserInput: !!message.user_input,
      userInputKeys: Object.keys(userInput),
      userInput: userInput
    })

    try {
      // 构建用户消息的 contentBlocks（包含文本和图片）
      const userContentBlocks = []
      if (finalMessageContent) {
        userContentBlocks.push({ type: 'text', text: finalMessageContent })
      }
      // 添加图片 blocks
      uploadedSuccessImages.forEach(img => {
        userContentBlocks.push({
          type: 'image',
          image_url: img.url,
          thumbnail_url: img.thumbnail_url,
          alt: img.file?.name || '上传的图片'
        })
      })

      // 先添加用户消息到列表，并添加"正在思考"的临时消息
      setMessages(prev => [
        ...prev,
        {
          role: 'user',
          content: finalMessageContent,
          contentBlocks: userContentBlocks.length > 0 ? userContentBlocks : undefined
        },
        {
          role: 'thinking',
          contentBlocks: [
            { type: 'text', text: ' ' }
          ]
        }
      ])

      // 如果有未提交的选择被添加到消息中，立即标记为已提交
      // 因为这些选择已经随消息发送了，不应该再算作"未提交的内容"
      if (unsubmittedChoiceRefs.length > 0 && !contentOverride) {
        setSubmittedChoices(prev => {
          const newSubmitted = { ...prev }
          unsubmittedChoiceRefs.forEach(({ msgIndex, blockIdx }) => {
            if (!newSubmitted[msgIndex]) {
              newSubmitted[msgIndex] = {}
            }
            newSubmitted[msgIndex][blockIdx] = true
          })
          return newSubmitted
        })
      }

      // 如果不是传入的内容覆盖，则清空输入框和图片
      if (!contentOverride) {
        setInputValue('')
        clearUploadedImages()
      }

      // 发送 POST 请求
      console.log('sendMessage - 开始发送 POST 请求到:', postUrl)
      console.log('sendMessage - 请求体:', JSON.stringify(message, null, 2))

      const requestStartTime = Date.now()
      const response = await sendPostRequest(
        postUrl,
        message,
        {
          headers: {
            'Accept': 'text/event-stream',
            'Cache-Control': 'no-cache'
          }
        }
      )
      const requestDuration = Date.now() - requestStartTime
      console.log(`sendMessage - 请求完成，耗时: ${requestDuration}ms`)

      console.log('sendMessage - POST 请求已发送，响应状态:', response.status, response.statusText)
      console.log('sendMessage - 响应头:', {
        'content-type': response.headers.get('content-type'),
        'cache-control': response.headers.get('cache-control')
      })

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`)
      }

      // 确保响应是流式的
      if (!response.body) {
        throw new Error('ReadableStream not supported')
      }

      console.log('sendMessage - 响应体是流式的，开始读取...')

      // 使用 fetch API 读取流式响应
      const reader = response.body.getReader()
      const isCancelledRef = { current: false }

      // 将 reader 添加到活跃列表
      activeReadersRef.current.add(reader)

      // 在 reader 完成后从活跃列表移除
      const cleanup = () => {
        activeReadersRef.current.delete(reader)
      }

      // 在后台处理 SSE 流（不阻塞 UI）
      processSSEStream(reader, isCancelledRef)
        .finally(cleanup)
        .then(() => {
          console.log('sendMessage - SSE 流处理完成')
        })
        .catch(error => {
          console.error('sendMessage - 处理 SSE 流时出错:', error)
          setMessages(prev => {
            const filteredPrev = prev.filter(msg => msg.role !== 'thinking')
            return [
              ...filteredPrev,
              { role: 'error', content: `❌ 处理响应时出错: ${error.message}` }
            ]
          })
          antdMessage.error('处理响应时出错: ' + error.message)
        })
    } catch (error) {
      console.error('发送消息失败:', error)
      console.error('发送消息错误详情:', {
        name: error.name,
        message: error.message,
        url: postUrl,
        stack: error.stack
      })

      // 移除 thinking 消息
      setMessages(prev => {
        const filteredPrev = prev.filter(msg => msg.role !== 'thinking')
        return [
          ...filteredPrev,
          { role: 'error', content: `❌ 发送消息失败: ${error.message}` }
        ]
      })

      // 显示更详细的错误信息
      if (error.name === 'TypeError' && error.message.includes('Failed to fetch')) {
        antdMessage.error(`无法连接到服务器: ${postUrl}\n请检查后端服务是否启动`)
      } else {
        antdMessage.error('发送消息失败: ' + error.message)
      }
    }
  }, [
    inputValue,
    brand,
    product,
    sellingPoint,
    creativeIdea,
    slogan,
    selectedOption,
    language,
    aspectRatio,
    style,
    messages,
    messageChoiceSelections,
    submittedChoices,
    uploadedImages,
    userId,
    sendPostRequest,
    processSSEStream
  ])

  // 通用的重新初始化 session 函数
  // 注意：SSE 每次请求都是独立的，不存在持久连接
  // 重新初始化实际上是重新发起初始化请求，建立新的 session
  const reinitializeSession = useCallback(async (clearMessages = false) => {
    if (isConnectingRef.current) {
      return
    }

    try {
      // 取消所有活跃的请求 reader（如果有正在处理的消息）
      if (activeReadersRef.current.size > 0) {
        console.log(`取消 ${activeReadersRef.current.size} 个活跃的 SSE 请求`)
        const readersToCancel = Array.from(activeReadersRef.current)
        activeReadersRef.current.clear()
        readersToCancel.forEach(reader => {
          reader.cancel().catch(err => {
            console.log('取消 reader 时出错（可能已关闭）:', err)
          })
        })
      }

      // 如果需要，清空消息列表和选择状态
      if (clearMessages) {
        setMessages([])
        setMessageChoiceSelections({})
        setSubmittedChoices({})
        if (streamingParserRef.current) {
          streamingParserRef.current.reset()
          streamingParserRef.current = null
        }
      }

      // 清空旧的 session_id
      sessionIdRef.current = ''
      setSessionId('')
      sessionStorage.removeItem('chat_session_id')

      // 重置连接状态
      isConnectedRef.current = false
      setIsConnected(false)
      isConnectingRef.current = false

      // 重新调用 connect 函数来初始化新的 session
      // connect 会发送一个空消息请求，后端会返回新的 session_id 和欢迎语
      if (connectRef.current) {
        await connectRef.current()
      }
    } catch (error) {
      console.error('重新初始化失败:', error)
      antdMessage.error('重新初始化失败，请稍后重试')
    }
  }, [])

  // 重置会话 - 重新初始化 session 并清空消息历史
  const resetSession = useCallback(async () => {
    antdMessage.info('正在重置会话...')
    await reinitializeSession(true)
  }, [reinitializeSession])

  // 刷新对话 - 只刷新右侧对话部分，保留 session_id 并重新加载历史
  const refreshChat = useCallback(async () => {
    if (isConnectingRef.current) {
      return
    }

    try {
      // 取消所有活跃的请求 reader（如果有正在处理的消息）
      if (activeReadersRef.current.size > 0) {
        console.log(`刷新对话 - 取消 ${activeReadersRef.current.size} 个活跃的 SSE 请求`)
        const readersToCancel = Array.from(activeReadersRef.current)
        activeReadersRef.current.clear()
        readersToCancel.forEach(reader => {
          reader.cancel().catch(err => {
            console.log('取消 reader 时出错（可能已关闭）:', err)
          })
        })
      }

      // 清空消息列表和选择状态（但保留 session_id）
      setMessages([])
      setMessageChoiceSelections({})
      setSubmittedChoices({})
      if (streamingParserRef.current) {
        streamingParserRef.current.reset()
        streamingParserRef.current = null
      }

      // 重置连接状态
      isConnectedRef.current = false
      setIsConnected(false)
      isConnectingRef.current = false

      // 重新调用 connect 函数，会使用当前的 session_id 恢复历史消息
      if (connectRef.current) {
        antdMessage.info('正在刷新对话...')
        await connectRef.current()
      }
    } catch (error) {
      console.error('刷新对话失败:', error)
      antdMessage.error('刷新对话失败，请稍后重试')
    }
  }, [])

  // 清理图片预览 URL 的逻辑已移至 useImageUpload Hook 中

  // 处理回车键
  const handleKeyPress = (e) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      sendMessage()
    }
  }

  // 处理 F5 快捷键刷新对话
  useEffect(() => {
    const handleKeyDown = (e) => {
      // F5 键刷新对话
      if (e.key === 'F5') {
        const target = e.target
        // 如果焦点在输入框或文本区域中，不处理（让用户正常输入）
        if (target.tagName === 'TEXTAREA' || target.tagName === 'INPUT') {
          return
        }
        // 阻止浏览器默认的页面刷新行为
        e.preventDefault()
        refreshChat()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => {
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [refreshChat])

  // 图片上传处理函数已移至 useImageUpload Hook 中

  // 图片上传处理函数已移至 useImageUpload Hook 中

  // 触发文件选择（右侧输入框）
  const handleUploadClick = () => {
    fileInputRef.current?.click()
  }

  return (
    <Layout className="app-layout">
      {/* 左侧边栏 */}
      <Sider width="50%" className="app-sider">
        <div className="scrollable-container">
          {/* 输入框区域 */}
          <div className="section-container">
            <Title level={5} style={{ marginBottom: '16px' }}>
              基本信息
            </Title>
            <Space direction="vertical" className="flex-container" size="middle">
              <Flex gap="middle" className="flex-container">
                <div className="flex-item-40">
                  <Text strong className="form-label">品牌</Text>
                  <Input
                    value={brand}
                    onChange={(e) => setBrand(e.target.value)}
                    placeholder="请输入品牌名称"
                  />
                </div>
                <div className="flex-item-60">
                  <Text strong className="form-label">产品</Text>
                  <Input
                    value={product}
                    onChange={(e) => setProduct(e.target.value)}
                    placeholder="请输入产品名称"
                  />
                </div>
              </Flex>
              <div>
                <Text strong className="form-label">卖点</Text>
                <TextArea
                  value={sellingPoint}
                  onChange={(e) => setSellingPoint(e.target.value)}
                  placeholder="请输入产品卖点"
                  rows={3}
                />
              </div>
              <div>
                <Text strong className="form-label">创意想法</Text>
                <TextArea
                  value={creativeIdea}
                  onChange={(e) => setCreativeIdea(e.target.value)}
                  placeholder="请输入创意想法"
                  rows={4}
                />
              </div>
              <div>
                <Text strong className="form-label">口号</Text>
                <Input
                  value={slogan}
                  onChange={(e) => setSlogan(e.target.value)}
                  placeholder="请输入口号/标语"
                />
              </div>
              <div>
                <Text strong className="form-label">产品图片</Text>
                <input
                  ref={sidebarFileInputRef}
                  type="file"
                  accept="image/*"
                  multiple
                  onChange={handleSidebarFileSelect}
                  style={{ display: 'none' }}
                />
                <Button
                  icon={<PlusOutlined />}
                  onClick={() => sidebarFileInputRef.current?.click()}
                  style={{ width: '100%' }}
                >
                  上传图片
                </Button>
                {sidebarImages.length > 0 && (
                  <div className="image-grid">
                    {sidebarImages.map(img => (
                      <div
                        key={img.id}
                        className={`image-preview-container ${img.uploading ? 'image-preview-container-uploading' : ''}`}
                      >
                        {img.uploading ? (
                          <div className="image-loading">
                            <Spin size="small" />
                          </div>
                        ) : (
                          <img
                            src={img.thumbnail_url || img.url || img.preview}
                            alt={img.file.name}
                            className="image-preview"
                          />
                        )}
                        <Button
                          type="text"
                          icon={<CloseOutlined />}
                          onClick={() => handleRemoveSidebarImage(img.id)}
                          className="image-remove-button"
                        />
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </Space>
          </div>

          {/* 设置区域 - 语言、宽高比、模板选择 */}
          <div className="section-container">
            <Title level={5} style={{ marginBottom: '16px' }}>
              设置
            </Title>
            <Flex gap="middle" className="flex-container">
              <div className="flex-item-30">
                <Text strong className="form-label-small">语言</Text>
                <Select
                  value={language}
                  onChange={(value) => setLanguage(value)}
                  style={{ width: '100%' }}
                  options={[
                    { label: 'English', value: 'English' },
                    { label: 'Chinese', value: 'Chinese' }
                  ]}
                />
              </div>
              <div className="flex-item-30">
                <Text strong className="form-label-small">宽高比</Text>
                <Select
                  value={aspectRatio}
                  onChange={(value) => setAspectRatio(value)}
                  style={{ width: '100%' }}
                  options={[
                    { label: '3:4', value: '3:4' },
                    { label: '9:16', value: '9:16' },
                    { label: '16:9', value: '16:9' },
                    { label: '4:3', value: '4:3' }
                  ]}
                />
              </div>
              <div className="flex-item-30">
                <Text strong className="form-label-small">模板</Text>
                <Select
                  value={selectedOption}
                  onChange={(value) => setSelectedOption(value)}
                  style={{ width: '100%' }}
                  options={formatOptions.map(option => ({
                    label: option.label,
                    value: option.value
                  }))}
                />
              </div>
            </Flex>
            <div style={{ marginTop: '16px' }}>
              <Text strong className="form-label-small">样式</Text>
              <Select
                value={style}
                onChange={(value) => setStyle(value)}
                style={{ width: '100%' }}
                placeholder="请选择样式"
                allowClear
                options={styleOptions.map(option => ({
                  label: option.label,
                  value: option.value
                }))}
              />
            </div>
          </div>
        </div>
        {/* 左侧区域中间的 Alert 和半透明背景 */}
        {showActionAlert && (
          <>
            {/* 半透明背景遮罩 */}
            <div
              className="alert-overlay"
              onClick={() => setShowActionAlert(false)}
            />
            {/* Alert 内容 */}
            <div className="alert-container">
              <Alert
                message="开始制作啦"
                description="正在为您生成视频广告，请稍候..."
                type="success"
                showIcon
                closable
                onClose={() => setShowActionAlert(false)}
              />
            </div>
          </>
        )}
        {/* 底部 Action 按钮 */}
        <div className="bottom-button-container">
          <Button
            type="primary"
            block
            onClick={() => {
              setShowActionAlert(true)
            }}
          >
            Action
          </Button>
        </div>
      </Sider>

      {/* 右侧聊天区域 */}
      <Layout className="right-layout">
        {/* 顶部状态栏 */}
        <Header className="app-header">
          <Title level={4} className="header-title">
            Formula 小助手 (SSE)
          </Title>
          <Space>
            <Badge
              status={isConnected ? 'success' : 'error'}
              text={isConnected ? '已连接' : '未连接'}
            />
            {sessionId && (
              <Text type="secondary" className="session-text">
                会话: {sessionId.substring(0, 8)}...
              </Text>
            )}
            <Button
              icon={<SyncOutlined />}
              onClick={refreshChat}
              title="刷新对话（F5）"
            >
              刷新
            </Button>
            <Button
              icon={<ReloadOutlined />}
              onClick={resetSession}
            >
              重置会话
            </Button>
          </Space>
        </Header>

        {/* 消息列表 */}
        <Content className="app-content">
          <div className="content-inner">
            {messages.map((msg, msgIndex) => {
              // 获取当前消息的选择状态（只包含当前消息的）
              const currentSelections = messageChoiceSelections[msgIndex] || {}

              // 找出当前消息中的所有 ChoiceBlock
              const choiceBlocks = msg.contentBlocks?.filter((b, idx) => b.type === 'choice') || []

              // 检查当前消息的所有 ChoiceBlock 是否都已完成选择
              const allChoicesComplete = choiceBlocks.length > 0 && choiceBlocks.every((block, idx) => {
                const blockIdx = msg.contentBlocks.findIndex(b => b === block)
                const selections = currentSelections[blockIdx] || []
                return selections.length > 0
              })

              // 处理选择变化（只更新当前消息的状态）
              const handleChoiceChange = (targetMsgIndex, blockIdx, values) => {
                // 确保只更新目标消息的状态
                if (targetMsgIndex !== msgIndex) {
                  console.warn('尝试更新其他消息的选择状态，已忽略')
                  return
                }

                // 确保 values 是数组，并且只包含基本类型值（字符串、数字、布尔值）
                // 只存储可序列化的基本类型，不存储对象、函数或 React 元素
                const safeValues = Array.isArray(values)
                  ? values.filter(v => {
                    // 只保留字符串、数字、布尔值这三种基本类型
                    return typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean'
                  })
                  : []

                setMessageChoiceSelections(prev => ({
                  ...prev,
                  [msgIndex]: {
                    ...(prev[msgIndex] || {}),
                    [blockIdx]: safeValues
                  }
                }))

                // 当用户修改选择时，清除该选择的提交标记，使新选择可以被自动添加
                setSubmittedChoices(prev => {
                  if (prev[msgIndex] && prev[msgIndex][blockIdx]) {
                    const newSubmitted = { ...prev }
                    newSubmitted[msgIndex] = { ...newSubmitted[msgIndex] }
                    delete newSubmitted[msgIndex][blockIdx]
                    return newSubmitted
                  }
                  return prev
                })
              }

              // 提交当前消息的所有选择（只包含当前消息的 ChoiceBlock）
              const handleSubmitAllChoices = () => {
                // 只收集当前消息（msgIndex）的 ChoiceBlock
                const allSelections = choiceBlocks.map((block, idx) => {
                  const blockIdx = msg.contentBlocks.findIndex(b => b === block)
                  const selections = currentSelections[blockIdx] || []
                  const selectedOptions = block.options
                    ?.filter(opt => selections.includes(opt.value))
                    .map(opt => opt.value) || []
                  return { block, blockIdx, selections: selectedOptions }
                })

                // 标记这些选择为已提交
                setSubmittedChoices(prev => {
                  const newSubmitted = { ...prev }
                  if (!newSubmitted[msgIndex]) {
                    newSubmitted[msgIndex] = {}
                  }
                  allSelections.forEach(({ blockIdx }) => {
                    newSubmitted[msgIndex][blockIdx] = true
                  })
                  return newSubmitted
                })

                // 组合当前消息的所有选择
                const combinedMessage = allSelections
                  .map(({ block, selections }) => {
                    const labels = block.options
                      ?.filter(opt => selections.includes(opt.value))
                      .map(opt => opt.label) || []
                    return labels.join(', ')
                  })
                  .filter(Boolean)
                  .join(' | ')

                // 发送消息（只包含当前消息的选择）
                sendMessage(combinedMessage)
              }

              return (
                <div
                  key={msgIndex}
                  className={`message-container message-container-${msg.role}`}
                >
                  <Card
                    size="small"
                    className={`message-card message-card-${msg.role}`}
                    bodyStyle={{
                      padding: '12px 16px',
                      color: msg.role === 'user' ? '#fff' : undefined
                    }}
                  >
                    <div className="message-content">
                      {msg.contentBlocks && Array.isArray(msg.contentBlocks) ? (
                        <>
                          {/* 如果有 ContentBlock[] 数组，按类型渲染 */}
                          {msg.contentBlocks.map((block, idx) => {
                            if (!block || typeof block !== 'object') {
                              return <span key={idx}>{String(block)}</span>
                            }
                            // 处理 thinking block（流式解析中未完成的 block）
                            if (block.type === 'thinking') {
                              return (
                                <span
                                  key={idx}
                                  className="thinking-text"
                                >
                                  {(block.text || '思考中').replace(/\.{3,}/g, '').replace(/…/g, '')}
                                  <ThinkingDots />
                                </span>
                              )
                            }
                            switch (block.type) {
                              case 'text':
                                // 如果是 thinking 角色的消息，在文本后面添加 thinking dots
                                const isThinkingRole = msg.role === 'thinking'
                                return (
                                  <span
                                    key={idx}
                                    className={isThinkingRole ? 'thinking-text' : ''}
                                  >
                                    {block.text || ''}
                                    {isThinkingRole && <ThinkingDots />}
                                  </span>
                                )
                              case 'image':
                                // 优先使用 thumbnail_url，如果没有则使用 image_url
                                const imageSrc = block.thumbnail_url || block.image_url
                                return (
                                  <img
                                    key={idx}
                                    src={imageSrc}
                                    alt={block.alt || ''}
                                    className={`media-image media-image-${msg.role}`}
                                    onError={(e) => {
                                      // 如果缩略图加载失败，尝试加载原图
                                      if (block.thumbnail_url && e.target.src !== block.image_url) {
                                        e.target.src = block.image_url
                                      }
                                    }}
                                  />
                                )
                              case 'video':
                                return (
                                  <video
                                    key={idx}
                                    src={block.video_url}
                                    controls
                                    poster={block.poster}
                                    className="media-video"
                                  />
                                )
                              case 'audio':
                                return (
                                  <audio
                                    key={idx}
                                    src={block.audio_url}
                                    controls
                                    className="media-audio"
                                  >
                                    {block.title || '音频'}
                                  </audio>
                                )
                              case 'action':
                                return (
                                  <Button
                                    key={idx}
                                    type="primary"
                                    onClick={() => {
                                      if (block.action === 'open_url') {
                                        window.open(block.value, '_blank')
                                      } else if (block.action === 'copy') {
                                        navigator.clipboard.writeText(block.value)
                                        antdMessage.success('已复制到剪贴板')
                                      } else if (block.action === 'submit') {
                                        // 发送 content 为 "confirm" 的消息
                                        sendMessage('confirm')
                                      }
                                    }}
                                    className="action-button"
                                  >
                                    {block.label || '操作'}
                                  </Button>
                                )
                              case 'choice':
                                return (
                                  <ChoiceBlockComponent
                                    key={idx}
                                    block={block}
                                    blockIdx={idx}
                                    msgIndex={msgIndex}
                                    selectedValues={currentSelections[idx] || []}
                                    onSelectionChange={handleChoiceChange}
                                    isComplete={(currentSelections[idx] || []).length > 0}
                                  />
                                )
                              case 'collapse':
                                // 如果 block 有 open 属性，使用它；否则默认折叠
                                const isOpen = block.open !== undefined ? block.open : false
                                return (
                                  <details key={idx} open={isOpen} className="collapse-container">
                                    <summary>{block.summary || '展开'}</summary>
                                    <div className="collapse-content">
                                      {block.content && Array.isArray(block.content)
                                        ? block.content.map((subBlock, subIdx) => {
                                          if (subBlock.type === 'text') {
                                            return <div key={subIdx}>{subBlock.text}</div>
                                          }
                                          return null
                                        })
                                        : null}
                                    </div>
                                  </details>
                                )
                              case 'trigger':
                                // 处理 TriggerBlock，当 action 是 "start_production" 时，自动触发 Action Alert
                                if (block.action === 'start_production') {
                                  // 使用 setTimeout 确保在渲染完成后再触发
                                  setTimeout(() => {
                                    setShowActionAlert(true)
                                  }, 100)
                                }
                                // TriggerBlock 不显示任何 UI，只是触发动作
                                return null
                              default:
                                return <span key={idx}>{String(block)}</span>
                            }
                          })}

                          {/* 如果消息还在接收中，显示思考中的三个点 */}
                          {!msg.complete && msg.role === 'assistant' && (
                            <span
                              className="thinking-dots-container mt-8 thinking-text"
                            >
                              <ThinkingDots />
                            </span>
                          )}

                          {/* 统一的提交按钮 - 只针对当前消息 */}
                          {choiceBlocks.length > 0 && (
                            <Button
                              type="primary"
                              onClick={handleSubmitAllChoices}
                              disabled={!allChoicesComplete}
                              className="submit-button"
                            >
                              提交选择 ({choiceBlocks.length} 个选项)
                            </Button>
                          )}
                        </>
                      ) : (
                        // 如果没有 ContentBlock[] 数组，直接显示文本内容
                        <>
                          <span>
                            {typeof msg.content === 'string'
                              ? msg.content
                              : '[无法显示的内容格式]'}
                          </span>
                          {/* 如果消息还在接收中，显示思考中的三个点 */}
                          {!msg.complete && msg.role === 'assistant' && (
                            <span
                              className="thinking-dots-container ml-4 thinking-text"
                            >
                              <ThinkingDots />
                            </span>
                          )}
                        </>
                      )}
                    </div>
                  </Card>
                </div>
              )
            })}
            <div ref={messagesEndRef} />
          </div>
        </Content>

        {/* 输入区域 */}
        <div className="input-area">
          <div className="content-inner">
            {/* 图片预览区域 */}
            {uploadedImages.length > 0 && (
              <div className="uploaded-images-container">
                {uploadedImages.map(img => (
                  <div
                    key={img.id}
                    className={`image-preview-container ${img.uploading ? 'image-preview-container-uploading' : ''}`}
                  >
                    {img.uploading ? (
                      <div className="image-loading">
                        <Spin size="small" />
                      </div>
                    ) : (
                      <img
                        src={img.thumbnail_url || img.url || img.preview}
                        alt={img.file.name}
                        className="image-preview"
                      />
                    )}
                    <Button
                      type="text"
                      icon={<CloseOutlined />}
                      onClick={() => handleRemoveImage(img.id)}
                      className="image-remove-button"
                    />
                  </div>
                ))}
              </div>
            )}

            {/* 输入框和按钮 */}
            <Space.Compact className="compact-input">
              <input
                ref={fileInputRef}
                type="file"
                accept="image/*"
                multiple
                onChange={handleFileSelect}
                style={{ display: 'none' }}
              />
              <Button
                icon={<PlusOutlined />}
                onClick={handleUploadClick}
                className="upload-button"
              />
              <TextArea
                value={inputValue}
                onChange={(e) => setInputValue(e.target.value)}
                onKeyPress={handleKeyPress}
                placeholder="在这输入内容"
                rows={3}
                className="text-area"
              />
              <Button
                type="primary"
                icon={<SendOutlined />}
                onClick={() => sendMessage()}
                disabled={(!inputValue.trim() && uploadedImages.filter(img => img.url && !img.uploading).length === 0) || uploadedImages.some(img => img.uploading)}
                className="send-button"
              >
                发送
              </Button>
            </Space.Compact>
          </div>
        </div>
      </Layout>
    </Layout>
  )
}

export default AppSSE

