/**
 * ContentBlock 渲染工具
 * 将 ContentBlock 数组转换为纯文本字符串，用于日志记录、消息存储等场景
 */

/**
 * 渲染 ContentBlock 数组为纯文本
 * 
 * @param {Array|any} blocks - ContentBlock 数组或其他类型的内容
 * @returns {string} 渲染后的文本内容
 * 
 * @typedef {Object} ContentBlock - 内容块对象
 * @property {string} type - 内容类型：'text' | 'image' | 'video' | 'audio' | 'action' | 'choice' | 'collapse'
 * @property {string} [text] - 文本内容（type='text' 时）
 * @property {string} [image_url] - 图片 URL（type='image' 时）
 * @property {string} [alt] - 图片替代文本（type='image' 时）
 * @property {string} [video_url] - 视频 URL（type='video' 时）
 * @property {string} [audio_url] - 音频 URL（type='audio' 时）
 * @property {string} [title] - 标题（type='audio' | 'choice' 时）
 * @property {string} [label] - 标签文本（type='action' | 'choice' 选项时）
 * @property {Array} [options] - 选项列表（type='choice' 时）
 * @property {string} [summary] - 折叠区域摘要（type='collapse' 时）
 * @property {Array} [content] - 嵌套内容（type='collapse' 时）
 * 
 * @example
 * // 示例 1: 文本块
 * const blocks = [
 *   { type: 'text', text: 'Hello World' }
 * ]
 * renderContentBlocks(blocks) // => 'Hello World'
 * 
 * @example
 * // 示例 2: 混合内容
 * const blocks = [
 *   { type: 'text', text: '请查看图片：' },
 *   { type: 'image', image_url: 'https://example.com/img.jpg', alt: '示例图片' },
 *   { type: 'action', label: '点击查看' }
 * ]
 * renderContentBlocks(blocks)
 * // => '请查看图片：[图片: https://example.com/img.jpg (示例图片)][操作: 点击查看]'
 * 
 * @example
 * // 示例 3: 选择块
 * const blocks = [
 *   {
 *     type: 'choice',
 *     title: '请选择颜色',
 *     options: [
 *       { label: '红色', value: 'red' },
 *       { label: '蓝色', value: 'blue' }
 *     ]
 *   }
 * ]
 * renderContentBlocks(blocks)
 * // => '请选择颜色\n- 红色\n- 蓝色'
 * 
 * @example
 * // 示例 4: 非数组输入
 * renderContentBlocks('Hello') // => 'Hello'
 * renderContentBlocks(123)     // => '123'
 * renderContentBlocks(null)    // => 'null'
 */
export const renderContentBlocks = (blocks) => {
    // 如果不是数组，直接转换为字符串返回
    if (!Array.isArray(blocks)) {
        return String(blocks)
    }

    return blocks.map(block => {
        // 处理非对象类型的 block
        if (!block || typeof block !== 'object') {
            return String(block)
        }

        // 根据 block 类型进行不同的渲染
        switch (block.type) {
            case 'text':
                return block.text || ''

            case 'image':
                return `[图片: ${block.image_url || ''}${block.alt ? ` (${block.alt})` : ''}]`

            case 'video':
                return `[视频: ${block.video_url || ''}]`

            case 'audio':
                return `[音频: ${block.audio_url || ''}${block.title ? ` - ${block.title}` : ''}]`

            case 'action':
                return `[操作: ${block.label || ''}]`

            case 'choice':
                const choiceText = block.title ? `${block.title}\n` : ''
                const optionsText = block.options
                    ? block.options.map(opt => `- ${opt.label}`).join('\n')
                    : ''
                return `${choiceText}${optionsText}`

            case 'collapse':
                // 递归渲染嵌套内容
                const collapseContent = block.content ? renderContentBlocks(block.content) : ''
                return `${block.summary || ''}\n${collapseContent}`

            default:
                return String(block)
        }
    }).join('')
}

