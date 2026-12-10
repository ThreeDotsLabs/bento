package remenvserver

import (
	"context"
	"runtime/debug"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) recovered(what string, then func()) {
	r := recover()
	if r == nil {
		return
	}
	s.logf("bento's server: %s panicked and ended alone, the rest serves on: %v\n%s", what, r, debug.Stack())
	if then != nil {
		then()
	}
}

func keptOn(then func()) {
	if recover() != nil && then != nil {
		then()
	}
}

const serverFailedWords = "bento's server failed while it answered. Its log there has why."

func (s *Server) recoverUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer s.recovered("the call "+info.FullMethod, func() {
		err = status.Error(codes.Internal, serverFailedWords)
	})
	return handler(ctx, req)
}

func (s *Server) recoverStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	defer s.recovered("the call "+info.FullMethod, func() {
		err = status.Error(codes.Internal, serverFailedWords)
	})
	return handler(srv, ss)
}
