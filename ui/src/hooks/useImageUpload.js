import { useState, useRef, useCallback } from 'react'
import { message as antdMessage } from 'antd'
import { uploadImage } from '../utils/upload'
import { validateImageFiles } from '../utils/fileValidation'

/**
 * 图片上传自定义 Hook
 * 提供图片选择、上传、删除等功能
 * 
 * @param {Object} options - 配置选项
 * @param {boolean} options.showSuccessMessage - 上传成功时是否显示消息，默认 false
 * @returns {Object} 返回图片列表和操作方法
 */
export const useImageUpload = (options = {}) => {
    const { showSuccessMessage = false } = options

    const [images, setImages] = useState([])
    const fileInputRef = useRef(null)

    /**
     * 处理文件选择
     * @param {Event} e - 文件选择事件
     */
    const handleFileSelect = useCallback(async (e) => {
        const files = Array.from(e.target.files || [])
        if (files.length === 0) return

        // 立即清空 input，允许重复选择同一文件
        if (fileInputRef.current) {
            fileInputRef.current.value = ''
        }

        // 验证所有文件
        const { validFiles, errors } = validateImageFiles(files)

        // 显示验证错误
        errors.forEach(error => antdMessage.error(error))

        // 并发上传所有有效文件
        const uploadPromises = validFiles.map(async (file) => {
            const preview = URL.createObjectURL(file)
            const id = Date.now() + Math.random().toString(36).substr(2, 9)

            // 先添加到列表，标记为上传中
            const imageItem = {
                id,
                file,
                preview,
                uploading: true
            }
            setImages(prev => [...prev, imageItem])

            // 上传图片
            try {
                const uploadResult = await uploadImage(file)

                // 检查图片是否还在列表中（可能用户在上传过程中删除了）
                setImages(prev => {
                    const stillExists = prev.some(img => img.id === id)
                    if (!stillExists) {
                        // 图片已被删除，忽略上传结果
                        return prev
                    }
                    // 更新图片项，添加 url 和 thumbnail_url，移除 uploading 状态
                    const updated = prev.map(img =>
                        img.id === id
                            ? { ...img, ...uploadResult, uploading: false }
                            : img
                    )
                    // 只有在图片还存在且需要显示消息时才显示成功消息
                    if (showSuccessMessage && updated.some(img => img.id === id)) {
                        antdMessage.success(`图片 ${file.name} 上传成功`)
                    }
                    return updated
                })
            } catch (error) {
                // 上传失败，检查图片是否还在列表中
                setImages(prev => {
                    const stillExists = prev.some(img => img.id === id)
                    if (!stillExists) {
                        // 图片已被删除，忽略错误
                        return prev
                    }
                    // 移除该项
                    const updated = prev.filter(img => img.id !== id)
                    if (imageItem.preview) {
                        URL.revokeObjectURL(imageItem.preview)
                    }
                    // 只有在图片还存在时才显示错误消息
                    if (prev.some(img => img.id === id)) {
                        antdMessage.error(`上传 ${file.name} 失败: ${error.message}`)
                    }
                    return updated
                })
            }
        })

        // 等待所有上传完成（但不阻塞，因为每个上传都是独立的）
        await Promise.allSettled(uploadPromises)
    }, [showSuccessMessage])

    /**
     * 删除图片
     * 注意：上传 API 不支持取消，所以这里只是从 UI 中移除
     * 上传请求会继续在后台进行，但上传完成时会检查图片是否还在列表中
     * 如果已被删除，则忽略上传结果，不会更新状态或显示消息
     * 
     * @param {string} id - 图片 ID
     */
    const handleRemoveImage = useCallback((id) => {
        setImages(prev => {
            const image = prev.find(img => img.id === id)
            if (image && image.preview) {
                URL.revokeObjectURL(image.preview)
            }
            return prev.filter(img => img.id !== id)
        })
    }, [])

    /**
     * 触发文件选择对话框
     */
    const triggerFileSelect = useCallback(() => {
        fileInputRef.current?.click()
    }, [])

    /**
     * 清空所有图片
     */
    const clearImages = useCallback(() => {
        // 清理所有预览 URL
        images.forEach(img => {
            if (img.preview) {
                URL.revokeObjectURL(img.preview)
            }
        })
        setImages([])
    }, [images])

    /**
     * 设置图片列表（用于从外部数据加载图片）
     */
    const setImagesList = useCallback((imagesList) => {
        setImages(imagesList)
    }, [])

    return {
        images,
        fileInputRef,
        handleFileSelect,
        handleRemoveImage,
        triggerFileSelect,
        clearImages,
        setImages: setImagesList
    }
}

