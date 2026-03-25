package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type SessionIDKey struct{}

var chatUserInputs sync.Map

// ImageData 图片数据
type ImageData struct {
	URL          string `json:"url"`           // 图片 URL
	ThumbnailURL string `json:"thumbnail_url"` // 缩略图 URL
	Filename     string `json:"filename"`      // 文件名
	Type         string `json:"type"`          // MIME 类型
}

type ChatUserInput struct {
	// SessionID    string `json:"session_id"`
	Brand         string      `json:"brand"`
	Product       string      `json:"product"`
	SellingPoint  string      `json:"selling_point"`
	CreativeIdea  string      `json:"creative_idea"`
	Slogan        string      `json:"slogan"`
	Formula       string      `json:"formula"`
	Language      string      `json:"language"`
	AspectRatio   string      `json:"aspect_ratio"`
	Style         string      `json:"style"`
	ProductImages []ImageData `json:"product_images"` // 产品图片列表（即使为空也包含）
}

func SaveUserInput(ctx context.Context, input ChatUserInput) (string, error) {
	sessionID := ctx.Value(SessionIDKey{}).(string)
	fmt.Printf("SaveUserInput: %+v\n SessionID: %+v\n", input, sessionID)
	chatUserInputs.Store(sessionID, input)

	return "success", nil
}

func GetUserInput(ctx context.Context, input ChatUserInput) (ChatUserInput, error) {
	sessionID := ctx.Value(SessionIDKey{}).(string)
	fmt.Printf("GetUserInput called, SessionID: %s\n", sessionID)
	value, ok := chatUserInputs.Load(sessionID)
	if !ok {
		return ChatUserInput{}, errors.New("session not found")
	}
	userInput := value.(ChatUserInput)

	// 打印详细信息用于调试
	fmt.Printf("GetUserInput 返回数据 - Brand: %s, Product: %s\n", userInput.Brand, userInput.Product)
	fmt.Printf("GetUserInput ProductImages 数量: %d\n", len(userInput.ProductImages))
	if len(userInput.ProductImages) > 0 {
		for i, img := range userInput.ProductImages {
			fmt.Printf("  ProductImage[%d]: URL=%s, Filename=%s\n", i, img.URL, img.Filename)
		}
	}

	// 序列化检查（用于调试）
	userInputJSON, err := json.Marshal(userInput)
	if err != nil {
		fmt.Printf("GetUserInput JSON 序列化失败: %v\n", err)
	} else {
		fmt.Printf("GetUserInput JSON 序列化结果: %s\n", string(userInputJSON))
	}

	return userInput, nil
}

func SaveUserInputTool() tool.InvokableTool {
	t, err := utils.InferTool("SaveUserInputTool", "保存用户输入的必要信息，可以保存你生成的必要信息", SaveUserInput)
	if err != nil {
		log.Fatal(err)
	}
	return t
}

func GetUserInputTool() tool.InvokableTool {
	t, err := utils.InferTool("GetUserInputTool", "查看用户输入的必要信息", GetUserInput)
	if err != nil {
		log.Fatal(err)
	}
	return t
}
