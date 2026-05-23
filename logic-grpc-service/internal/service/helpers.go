package service

import "time"

const timeLayout = "2006-01-02 15:04:05"

// formatTime 把时间统一格式化成前端易读的字符串。
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(timeLayout)
}

// parseInterviewTime 兼容前端传入的 RFC3339 和常见日期时间格式。
func parseInterviewTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02 15:04", value)
}
