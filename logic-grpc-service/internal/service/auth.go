package service

import (
	"context"
	"errors"
	"strings"

	"logic-grpc-service/internal/model"
	"logic-grpc-service/internal/rpc/recruitpb"

	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type AuthService struct {
	// 这行是 protoc 生成的“默认实现”，嵌入后才算完整实现 AuthServiceServer 接口。
	recruitpb.UnimplementedAuthServiceServer

	// Logic 层持有数据库连接，注册和登录的业务规则都在这里执行。
	db *gorm.DB
}

// NewAuthService 创建认证业务服务，注入数据库连接。
func NewAuthService(db *gorm.DB) *AuthService {
	return &AuthService{db: db}
}

// Register 校验用户名、密码和角色，使用 bcrypt 加密密码后创建用户。
func (s *AuthService) Register(ctx context.Context, req *recruitpb.RegisterRequest) (*recruitpb.RegisterResponse, error) {
	// gRPC 请求来自 Web 服务，不直接来自浏览器；但 Logic 仍然要做业务校验。
	username := strings.TrimSpace(req.Username)
	if len(username) < 3 || len(username) > 64 {
		return nil, status.Error(codes.InvalidArgument, "username length must be 3-64")
	}
	if len(req.Password) < 6 || len(req.Password) > 64 {
		return nil, status.Error(codes.InvalidArgument, "password length must be 6-64")
	}
	if req.Role != "hr" && req.Role != "candidate" {
		return nil, status.Error(codes.InvalidArgument, "role must be hr or candidate")
	}

	// 密码不能明文入库，bcrypt 会生成不可逆的密码哈希。
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "hash password failed")
	}

	user := model.User{
		Username:     username,
		PasswordHash: string(passwordHash),
		Role:         req.Role,
	}
	if err := s.db.WithContext(ctx).Create(&user).Error; err != nil {
		return nil, status.Error(codes.AlreadyExists, "username may already exist")
	}

	// Logic 不生成 JWT，只把用户信息返回给 Web，由 Web 面向浏览器签发 JWT。
	return &recruitpb.RegisterResponse{UserId: user.ID, Message: "register success"}, nil
}

// Login 校验用户名和密码，成功后返回用户身份信息给 Web 层签发 JWT。
func (s *AuthService) Login(ctx context.Context, req *recruitpb.LoginRequest) (*recruitpb.LoginResponse, error) {
	var user model.User
	err := s.db.WithContext(ctx).Where(&model.User{Username: strings.TrimSpace(req.Username)}).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.Unauthenticated, "invalid username or password")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "query user failed")
	}

	// 用 bcrypt 比对明文密码和数据库里的密码哈希。
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid username or password")
	}

	return &recruitpb.LoginResponse{UserId: user.ID, Username: user.Username, Role: user.Role}, nil
}
