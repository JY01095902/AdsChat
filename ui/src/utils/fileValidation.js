/**
 * 文件验证工具函数
 */

/**
 * 验证图片文件
 * @param {File} file - 要验证的文件
 * @param {Object} options - 验证选项
 * @param {number} options.maxSize - 最大文件大小（字节），默认 10MB
 * @returns {{ valid: boolean, error: string | null }}
 */
export const validateImageFile = (file, options = {}) => {
  const { maxSize = 10 * 1024 * 1024 } = options

  // 检查文件类型
  if (!file.type.startsWith('image/')) {
    return {
      valid: false,
      error: `文件 ${file.name} 不是图片格式`
    }
  }

  // 检查文件大小
  if (file.size > maxSize) {
    const maxSizeMB = Math.round(maxSize / 1024 / 1024)
    return {
      valid: false,
      error: `文件 ${file.name} 超过 ${maxSizeMB}MB 限制`
    }
  }

  return { valid: true, error: null }
}

/**
 * 批量验证图片文件
 * @param {File[]} files - 文件数组
 * @param {Object} options - 验证选项
 * @returns {{ validFiles: File[], errors: string[] }}
 */
export const validateImageFiles = (files, options = {}) => {
  const validFiles = []
  const errors = []

  for (const file of files) {
    const result = validateImageFile(file, options)
    if (result.valid) {
      validFiles.push(file)
    } else {
      errors.push(result.error)
    }
  }

  return { validFiles, errors }
}

