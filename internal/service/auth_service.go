package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/yourusername/auth-service/internal/config"
	"github.com/yourusername/auth-service/internal/models"
	"github.com/yourusername/auth-service/internal/repository"
	"github.com/yourusername/auth-service/pb"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrInvalidToken       = errors.New("invalid token")
	ErrTokenBlacklisted   = errors.New("token has been revoked")
	ErrWeakPassword       = errors.New("password must be at least 8 characters")
	ErrInvalidEmail       = errors.New("invalid email format")
)

type AuthService interface {
	pb.AuthServiceServer
}

type authService struct {
	pb.UnimplementedAuthServiceServer
	userRepo  repository.UserRepository
	tokenRepo repository.TokenRepository
	cfg       *config.Config
}

func NewAuthService(userRepo repository.UserRepository, tokenRepo repository.TokenRepository, cfg *config.Config) AuthService {
	return &authService{
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		cfg:       cfg,
	}
}

func (s *authService) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	if err := validateEmail(req.Email); err != nil {
		return nil, status.Error(codes.InvalidArgument, ErrInvalidEmail.Error())
	}

	if err := validatePassword(req.Password); err != nil {
		return nil, status.Error(codes.InvalidArgument, ErrWeakPassword.Error())
	}

	existingUser, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to check existing user")
	}
	if existingUser != nil {
		return nil, status.Error(codes.AlreadyExists, ErrUserAlreadyExists.Error())
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to hash password")
	}

	user := &models.User{
		Email:          req.Email,
		HashedPassword: string(hashedPassword),
		Roles:          []string{"user"},
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, status.Error(codes.Internal, "failed to create user")
	}

	return &pb.RegisterResponse{
		Message: "User registered successfully",
		UserId:  user.ID.String(),
	}, nil
}

func (s *authService) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthTokens, error) {
	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to find user")
	}
	if user == nil {
		return nil, status.Error(codes.Unauthenticated, ErrInvalidCredentials.Error())
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(req.Password)); err != nil {
		return nil, status.Error(codes.Unauthenticated, ErrInvalidCredentials.Error())
	}

	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate access token")
	}

	refreshToken, err := s.generateRefreshToken(user.ID.String())
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate refresh token")
	}

	return &pb.AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.cfg.GetJWTExpiryDuration().Seconds()),
	}, nil
}

func (s *authService) Refresh(ctx context.Context, req *pb.RefreshRequest) (*pb.AuthTokens, error) {
	if req.RefreshToken == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh token is required")
	}

	isBlacklisted, err := s.tokenRepo.IsBlacklisted(ctx, req.RefreshToken)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to check token blacklist")
	}
	if isBlacklisted {
		return nil, status.Error(codes.Unauthenticated, ErrTokenBlacklisted.Error())
	}

	userID, err := s.extractUserIDFromRefreshToken(req.RefreshToken)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, ErrInvalidToken.Error())
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, status.Error(codes.Unauthenticated, "user not found")
	}

	if err := s.tokenRepo.BlacklistToken(ctx, req.RefreshToken, s.cfg.GetRefreshExpiryDuration()); err != nil {
		return nil, status.Error(codes.Internal, "failed to blacklist old token")
	}

	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate access token")
	}

	newRefreshToken, err := s.generateRefreshToken(user.ID.String())
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate refresh token")
	}

	return &pb.AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    int64(s.cfg.GetJWTExpiryDuration().Seconds()),
	}, nil
}

func (s *authService) Validate(ctx context.Context, req *pb.ValidateRequest) (*pb.UserInfo, error) {
	if req.AccessToken == "" {
		return nil, status.Error(codes.InvalidArgument, "access token is required")
	}

	claims, err := s.validateAccessToken(req.AccessToken)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, ErrInvalidToken.Error())
	}

	rolesIface, ok := claims["roles"].([]interface{})
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "invalid roles in token")
	}
	roles := make([]string, len(rolesIface))
	for i, r := range rolesIface {
		roles[i], ok = r.(string)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "invalid role type in token")
		}
	}

	return &pb.UserInfo{
		UserId: claims["user_id"].(string),
		Email:  claims["email"].(string),
		Roles:  roles,
	}, nil
}

func (s *authService) Logout(ctx context.Context, req *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	if req.RefreshToken != "" {
		if err := s.tokenRepo.BlacklistToken(ctx, req.RefreshToken, s.cfg.GetRefreshExpiryDuration()); err != nil {
			return nil, status.Error(codes.Internal, "failed to blacklist token")
		}
	}

	return &pb.LogoutResponse{Success: true}, nil
}

func (s *authService) generateAccessToken(user *models.User) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"user_id": user.ID.String(),
		"email":   user.Email,
		"roles":   user.Roles,
		"exp":     now.Add(s.cfg.GetJWTExpiryDuration()).Unix(),
		"iat":     now.Unix(),
		"iss":     "auth-service",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWT_SECRET))
}

func (s *authService) generateRefreshToken(userID string) (string, error) {
	refreshToken := uuid.New().String() + ":" + userID
	return refreshToken, nil
}

func (s *authService) validateAccessToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.cfg.JWT_SECRET), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, ErrInvalidToken
}

func (s *authService) extractUserIDFromRefreshToken(token string) (uuid.UUID, error) {
	parts := strings.Split(token, ":")
	if len(parts) != 2 {
		return uuid.Nil, ErrInvalidToken
	}
	return uuid.Parse(parts[1])
}

func validateEmail(email string) error {
	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return ErrInvalidEmail
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return ErrWeakPassword
	}
	return nil
}
