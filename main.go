package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/minus-ai-org/ads-chat/repos"
	"github.com/minus-ai-org/ads-chat/sse"
)

// StartHTTPSSEServer 启动 HTTP 服务器（SSE 版本）
func StartHTTPSSEServer(port string) error {
	server, err := sse.NewChatServer()
	if err != nil {
		return fmt.Errorf("创建 SSE 聊天服务器失败: %v", err)
	}

	app := fiber.New(fiber.Config{
		// 可以在这里配置 Fiber 选项
	})

	// 添加 CORS 中间件
	allowOriginsEnv := os.Getenv("ALLOW_ORIGINS")
	if allowOriginsEnv == "" {
		allowOriginsEnv = "*"
	}

	// 解析允许的来源列表（支持逗号分隔的多个域名）
	var allowOrigins []string
	if allowOriginsEnv == "*" {
		allowOrigins = []string{"*"}
	} else {
		// 分割逗号分隔的域名，并去除空格
		origins := strings.Split(allowOriginsEnv, ",")
		for _, origin := range origins {
			trimmed := strings.TrimSpace(origin)
			if trimmed != "" {
				allowOrigins = append(allowOrigins, trimmed)
			}
		}
	}

	app.Use(cors.New(cors.Config{
		AllowOrigins:     allowOrigins,
		AllowMethods:     []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Cache-Control", "Expect"},
		ExposeHeaders:    []string{"Content-Type", "Cache-Control"},
		AllowCredentials: false,
	}))

	// 健康检查端点（放在前面，方便测试）
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("OK")
	})

	// SSE 路由
	app.Post("/sse", func(c fiber.Ctx) error {
		fmt.Println("SSE request received")
		return server.HandleSSE(c)
	})

	// 测试所有路由
	app.All("*", func(c fiber.Ctx) error {
		fmt.Printf("未匹配的路由: Method=%s, Path=%s\n", c.Method(), c.Path())
		return c.SendStatus(404)
	})

	log.Printf("HTTP SSE 服务器启动在端口 %s", port)
	log.Printf("SSE 端点: http://localhost:%s/sse", port)
	log.Printf("健康检查端点: http://localhost:%s/health", port)

	return app.Listen(":" + port)
}

// chatDemoSSE 启动 SSE 版本的聊天演示
func chatDemoSSE() {
	port := "8010" // 端口写死为 8010

	if err := StartHTTPSSEServer(port); err != nil {
		log.Fatalf("启动 SSE HTTP 服务器失败: %v", err)
	}
}

func main() {
	fmt.Println("[启动] 使用 SSE 模式")

	// 初始化 MongoDB 连接（可选，如果未设置环境变量会跳过）
	if err := repos.InitMongoDB(); err != nil {
		log.Printf("[启动] ⚠️  警告: MongoDB 初始化失败，消息将不会保存到数据库")
		log.Printf("[启动] 错误详情: %v", err)
		log.Printf("[启动] 提示: 设置以下环境变量以启用消息持久化:")
		log.Printf("[启动]   - DOCUMENT_DB_URI: MongoDB 连接字符串 (例如: mongodb://localhost:27017)")
		log.Printf("[启动]   - DOCUMENT_DB_NAME: 数据库名称 (例如: ads-chat)")
		log.Printf("[启动] 程序将继续运行，但消息不会保存到数据库")
	} else {
		log.Printf("[启动] ✅ MongoDB 初始化成功，消息将保存到数据库")
		log.Printf("[启动] 数据库: %s", repos.MongoDBDatabase.Name())
		// 确保程序退出时关闭 MongoDB 连接
		defer func() {
			if err := repos.CloseMongoDB(); err != nil {
				log.Printf("关闭 MongoDB 连接失败: %v", err)
			}
		}()
	}

	chatDemoSSE()
	// followup.Run()
}
