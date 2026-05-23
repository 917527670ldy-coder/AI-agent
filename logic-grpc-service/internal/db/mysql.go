package db

import (
	"database/sql"
	"fmt"
	"regexp"
	"time"

	"logic-grpc-service/internal/model"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// ConnectMySQL 连接 MySQL，配置连接池，并自动迁移业务表结构。
func ConnectMySQL(dsn string) (*gorm.DB, error) {
	if err := ensureDatabase(dsn); err != nil {
		return nil, err
	}

	gormDB, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := gormDB.AutoMigrate(&model.User{}); err != nil {
		return nil, err
	}
	if err := gormDB.AutoMigrate(
		&model.Job{},
		&model.CandidateProfile{},
		&model.Resume{},
		&model.Application{},
		&model.Interview{},
		&model.AIChatMessage{},
		&model.RAGIndex{},
	); err != nil {
		return nil, err
	}

	return gormDB, nil
}

// ensureDatabase 在连接 GORM 前确保目标数据库已经存在。
func ensureDatabase(dsn string) error {
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		return err
	}

	dbName := cfg.DBName
	if dbName == "" {
		return fmt.Errorf("mysql database name is empty")
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_]+$`).MatchString(dbName) {
		return fmt.Errorf("invalid mysql database name: %s", dbName)
	}

	cfg.DBName = ""
	serverDB, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer serverDB.Close()

	if err := serverDB.Ping(); err != nil {
		return err
	}

	_, err = serverDB.Exec(
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", dbName),
	)
	return err
}
