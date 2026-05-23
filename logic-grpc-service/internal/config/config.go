package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	GRPCAddr string
	MySQLDSN string
	OSS      OSSConfig
	AI       AIConfig
}

type OSSConfig struct {
	Endpoint        string
	Bucket          string
	AccessKeyID     string
	AccessKeySecret string
}

type AIConfig struct {
	Provider string
	APIKey   string
	BaseURL  string
	Model    string
	// EmbeddingModel 用于 RAG 向量检索，和对话模型分开配置。
	EmbeddingModel string
}

// Load 读取 .env 和系统环境变量，组装 Logic 服务启动所需配置。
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
	}
}

// getEnv 优先读取环境变量，没配置时使用默认值。
func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

// loadDotEnv 读取简单的 KEY=VALUE 格式配置文件，避免每次手动设置环境变量。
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
