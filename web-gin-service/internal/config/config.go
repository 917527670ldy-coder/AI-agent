package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	// Web HTTP 服务监听地址，例如 :8080。
	ServerAddr string

	// Logic gRPC 服务地址，Web 会通过它调用真正的业务服务。
	LogicGRPCAddr string

	// JWTSecret 仍然放在 Web，因为 JWT 是 Web 发给浏览器的登录凭证。
	JWTSecret string
}

// Load 读取 .env 和系统环境变量，组装 Web 服务启动配置。
func Load() Config {
	loadDotEnv(".env")

	return Config{
		ServerAddr:    getEnv("SERVER_ADDR", ":8080"),
		LogicGRPCAddr: getEnv("LOGIC_GRPC_ADDR", "127.0.0.1:9090"),
		JWTSecret:     getEnv("JWT_SECRET", "dev-secret-change-me"),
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
