package config

import (
	"bufio"
	"os"
	"strings"
)

// Config 是 web-gin-service 启动所需配置。
type Config struct {
	// ServerAddr 是 Web HTTP 服务监听地址，例如 :8080。
	ServerAddr string
	// LogicGRPCAddr 是 Logic gRPC 服务地址，Web 通过它调用核心业务。
	LogicGRPCAddr string
	// JWTSecret 用于签发和校验登录 Token。
	JWTSecret string
	// Redis 是 Redis 连接配置。
	Redis RedisConfig
}

// RedisConfig 是 Redis 连接参数。
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// Load 读取 .env 与系统环境变量，组装 Web 服务配置。
func Load() Config {
	loadDotEnv(".env")

	return Config{
		ServerAddr:    getEnv("SERVER_ADDR", ":8080"),
		LogicGRPCAddr: getEnv("LOGIC_GRPC_ADDR", "127.0.0.1:9090"),
		JWTSecret:     getEnv("JWT_SECRET", "dev-secret-change-me"),
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "127.0.0.1:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       0,
		},
	}
}

// getEnv 优先读取环境变量，否则使用默认值。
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
