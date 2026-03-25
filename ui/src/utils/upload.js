/**
 * 上传图片到服务器
 * @param {File} file - 要上传的图片文件
 * @param {string} userId - 用户 ID（可选，默认为 fake_user_id）
 * @returns {Promise<{url: string, thumbnail_url: string}>} 返回图片 URL 和缩略图 URL
 */
export const uploadImage = async (file, userId = 'fake_user_id_123') => {
  const formData = new FormData()
  formData.append('file', file)
  formData.append('user_id', userId)

  try {
    const response = await fetch('https://app-stg.minus-ai.com:8443/api/v1/upload', {
      method: 'POST',
      body: formData,
    })

    if (!response.ok) {
      const errorText = await response.text().catch(() => '无法读取错误信息')
      throw new Error(`上传失败: ${response.status}, ${errorText.substring(0, 200)}`)
    }

    const result = await response.json()
    
    if (!result.success) {
      throw new Error(result.error || '上传失败')
    }

    return {
      url: result.data.url,
      thumbnail_url: result.data.thumbnail_url
    }
  } catch (error) {
    console.error('上传图片失败:', error)
    throw error
  }
}

