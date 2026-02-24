package server

import (
	"fmt"
	"net"

	"github.com/yourusername/auth-service/internal/config"
	"github.com/yourusername/auth-service/internal/middleware"
	"github.com/yourusername/auth-service/internal/service"
	"github.com/yourusername/auth-service/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

type GRPCServer struct {
	pb.UnimplementedAuthServiceServer
	server   *grpc.Server
	listener net.Listener
	service  service.AuthService
	cfg      *config.Config
}

func NewGRPCServer(cfg *config.Config, authService service.AuthService) (*GRPCServer, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.ServerGRPCPort))
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %s: %w", cfg.ServerGRPCPort, err)
	}

	authInterceptor := middleware.NewAuthInterceptor(cfg)
	_ = authInterceptor

	server := grpc.NewServer(
		grpc.UnaryInterceptor(authInterceptor.Unary()),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             10,
			PermitWithoutStream: true,
		}),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionAge: 30,
		}),
	)

	pb.RegisterAuthServiceServer(server, authService)
	reflection.Register(server)

	return &GRPCServer{
		server:   server,
		listener: listener,
		service:  authService,
		cfg:      cfg,
	}, nil
}

func (s *GRPCServer) Start() error {
	fmt.Printf("gRPC server listening on port %s\n", s.cfg.ServerGRPCPort)
	return s.server.Serve(s.listener)
}

func (s *GRPCServer) Stop() {
	s.server.GracefulStop()
}
