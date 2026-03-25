package repos

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	// MongoDBClient 全局 MongoDB 客户端
	MongoDBClient *mongo.Client
	// MongoDBDatabase 全局 MongoDB 数据库
	MongoDBDatabase *mongo.Database
)

// InitMongoDB 初始化 MongoDB 连接
func InitMongoDB() error {
	uri := os.Getenv("DOCUMENT_DB_URI")
	if uri == "" {
		return fmt.Errorf("DOCUMENT_DB_URI 环境变量未设置")
	}

	dbName := os.Getenv("DOCUMENT_DB_NAME")
	if dbName == "" {
		return fmt.Errorf("DOCUMENT_DB_NAME 环境变量未设置")
	}

	// 解析 URI 并应用基本配置
	clientOptions := options.Client().ApplyURI(uri)

	// 从 URI 中解析并构建 TLS 配置
	tlsConfig, err := buildTLSConfigFromURI(uri)
	if err != nil {
		return fmt.Errorf("解析 DocumentDB URI 失败: %w", err)
	}

	if tlsConfig != nil {
		clientOptions.SetTLSConfig(tlsConfig)
	}

	// 设置连接超时时间（AWS DocumentDB 可能需要更长时间）
	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelConnect()

	client, err := mongo.Connect(connectCtx, clientOptions)
	if err != nil {
		return fmt.Errorf("初始化 DocumentDB 连接失败: %w", err)
	}

	// 测试连接
	pingCtx, cancelPing := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelPing()

	if err := client.Ping(pingCtx, nil); err != nil {
		client.Disconnect(context.Background())
		return fmt.Errorf("无法连接 DocumentDB: %w", err)
	}

	MongoDBClient = client
	MongoDBDatabase = client.Database(dbName)

	fmt.Printf("MongoDB 连接成功，数据库: %s\n", dbName)

	return nil
}

// buildTLSConfigFromURI 从 URI 中解析并构建 TLS 配置
func buildTLSConfigFromURI(uri string) (*tls.Config, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}

	query := parsed.Query()
	tlsEnabled := strings.EqualFold(query.Get("tls"), "true") || strings.EqualFold(query.Get("ssl"), "true")
	if !tlsEnabled {
		return nil, nil
	}

	tlsConfig := &tls.Config{}

	if caFile := query.Get("tlsCAFile"); caFile != "" {
		caBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("读取 DocumentDB CA 文件失败: %w", err)
		}

		rootCAs := x509.NewCertPool()
		if ok := rootCAs.AppendCertsFromPEM(caBytes); !ok {
			return nil, fmt.Errorf("加载 DocumentDB CA 证书失败")
		}
		tlsConfig.RootCAs = rootCAs
	}

	if allow := query.Get("tlsAllowInvalidHostnames"); strings.EqualFold(allow, "true") {
		tlsConfig.InsecureSkipVerify = true
	}

	return tlsConfig, nil
}

// CloseMongoDB 关闭 MongoDB 连接
func CloseMongoDB() error {
	if MongoDBClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return MongoDBClient.Disconnect(ctx)
	}
	return nil
}
