package config

import (
	"bufio"
	"os"
	"strings"
)

// Config 是 logic-grpc-service 启动所需配置。
type Config struct {
	GRPCAddr string
	MySQLDSN string
	OSS      OSSConfig
	AI       AIConfig
	Redis    RedisConfig
}

// RedisConfig 是 Redis 连接参数。
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// OSSConfig 是阿里云 OSS 连接参数。
type OSSConfig struct {
	Endpoint        string
	Bucket          string
	AccessKeyID     string
	AccessKeySecret string
}

// AIConfig 是大模型与向量模型配置。
type AIConfig struct {
	Provider string
	APIKey   string
	BaseURL  string
	Model    string
	// EmbeddingModel 用于 RAG 向量检索，和对话模型分开配置。
	EmbeddingModel string
}

// Load 读取 .env 与系统环境变量，组装 Logic 服务配置。
func Load() Config {
	loadDotEnv(".env")

	return Config{
		GRPCAddr: getEnv("LOGIC_GRPC_ADDR", ":9090"),
		MySQLDSN: getEnv("MYSQL_DSN", "root:ldy0011.@tcp(127.0.0.1:3306)/ai_recruit?parseTime=true&loc=Local"),
		OSS: OSSConfig{
			Endpoint:        getEnv("OSS_ENDPOINT", ""),
			Bucket:          getEnv("OSS_BUCKET", ""),
			AccessKeyID:     getEnv("OSS_ACCESS_KEY_ID", ""),
			AccessKeySecret: getEnv("OSS_ACCESS_KEY_SECRET", ""),
		},
		AI: AIConfig{
			Provider:       getEnv("AI_PROVIDER", "fallback"),
			APIKey:         getEnv("AI_API_KEY", ""),
			BaseURL:        getEnv("AI_BASE_URL", ""),
			Model:          getEnv("AI_MODEL", "qwen-plus"),
			EmbeddingModel: getEnv("AI_EMBEDDING_MODEL", "text-embedding-v4"),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "127.0.0.1:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       0,
		},
	}
}

// getEnv 优先读取环境变量，否则返回默认值。
func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

// loadDotEnv 读取简单 KEY=VALUE 文件，便于本地开发。
func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key != "" && os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}
