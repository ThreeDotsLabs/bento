package remenvv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

const _ = grpc.SupportPackageIsVersion9

const (
	Git_AddWorktree_FullMethodName     = "/bento.remenv.v1.Git/AddWorktree"
	Git_AddWorktreeFrom_FullMethodName = "/bento.remenv.v1.Git/AddWorktreeFrom"
	Git_Seed_FullMethodName            = "/bento.remenv.v1.Git/Seed"
	Git_Run_FullMethodName             = "/bento.remenv.v1.Git/Run"
)

type GitClient interface {
	AddWorktree(ctx context.Context, in *AddWorktreeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	AddWorktreeFrom(ctx context.Context, in *AddWorktreeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	Seed(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[SeedChunk, SeedReply], error)
	Run(ctx context.Context, in *GitRunRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[GitRunOutput], error)
}

type gitClient struct {
	cc grpc.ClientConnInterface
}

func NewGitClient(cc grpc.ClientConnInterface) GitClient {
	return &gitClient{cc}
}

func (c *gitClient) AddWorktree(ctx context.Context, in *AddWorktreeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Git_ServiceDesc.Streams[0], Git_AddWorktree_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[AddWorktreeRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Git_AddWorktreeClient = grpc.ServerStreamingClient[Progress]

func (c *gitClient) AddWorktreeFrom(ctx context.Context, in *AddWorktreeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Git_ServiceDesc.Streams[1], Git_AddWorktreeFrom_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[AddWorktreeRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Git_AddWorktreeFromClient = grpc.ServerStreamingClient[Progress]

func (c *gitClient) Seed(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[SeedChunk, SeedReply], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Git_ServiceDesc.Streams[2], Git_Seed_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[SeedChunk, SeedReply]{ClientStream: stream}
	return x, nil
}

type Git_SeedClient = grpc.ClientStreamingClient[SeedChunk, SeedReply]

func (c *gitClient) Run(ctx context.Context, in *GitRunRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[GitRunOutput], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Git_ServiceDesc.Streams[3], Git_Run_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[GitRunRequest, GitRunOutput]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Git_RunClient = grpc.ServerStreamingClient[GitRunOutput]

type GitServer interface {
	AddWorktree(*AddWorktreeRequest, grpc.ServerStreamingServer[Progress]) error
	AddWorktreeFrom(*AddWorktreeRequest, grpc.ServerStreamingServer[Progress]) error
	Seed(grpc.ClientStreamingServer[SeedChunk, SeedReply]) error
	Run(*GitRunRequest, grpc.ServerStreamingServer[GitRunOutput]) error
	mustEmbedUnimplementedGitServer()
}

type UnimplementedGitServer struct{}

func (UnimplementedGitServer) AddWorktree(*AddWorktreeRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method AddWorktree not implemented")
}
func (UnimplementedGitServer) AddWorktreeFrom(*AddWorktreeRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method AddWorktreeFrom not implemented")
}
func (UnimplementedGitServer) Seed(grpc.ClientStreamingServer[SeedChunk, SeedReply]) error {
	return status.Errorf(codes.Unimplemented, "method Seed not implemented")
}
func (UnimplementedGitServer) Run(*GitRunRequest, grpc.ServerStreamingServer[GitRunOutput]) error {
	return status.Errorf(codes.Unimplemented, "method Run not implemented")
}
func (UnimplementedGitServer) mustEmbedUnimplementedGitServer() {}
func (UnimplementedGitServer) testEmbeddedByValue()             {}

type UnsafeGitServer interface {
	mustEmbedUnimplementedGitServer()
}

func RegisterGitServer(s grpc.ServiceRegistrar, srv GitServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Git_ServiceDesc, srv)
}

func _Git_AddWorktree_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(AddWorktreeRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(GitServer).AddWorktree(m, &grpc.GenericServerStream[AddWorktreeRequest, Progress]{ServerStream: stream})
}

type Git_AddWorktreeServer = grpc.ServerStreamingServer[Progress]

func _Git_AddWorktreeFrom_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(AddWorktreeRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(GitServer).AddWorktreeFrom(m, &grpc.GenericServerStream[AddWorktreeRequest, Progress]{ServerStream: stream})
}

type Git_AddWorktreeFromServer = grpc.ServerStreamingServer[Progress]

func _Git_Seed_Handler(srv interface{}, stream grpc.ServerStream) error {
	return srv.(GitServer).Seed(&grpc.GenericServerStream[SeedChunk, SeedReply]{ServerStream: stream})
}

type Git_SeedServer = grpc.ClientStreamingServer[SeedChunk, SeedReply]

func _Git_Run_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(GitRunRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(GitServer).Run(m, &grpc.GenericServerStream[GitRunRequest, GitRunOutput]{ServerStream: stream})
}

type Git_RunServer = grpc.ServerStreamingServer[GitRunOutput]

var Git_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Git",
	HandlerType: (*GitServer)(nil),
	Methods:     []grpc.MethodDesc{},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "AddWorktree",
			Handler:       _Git_AddWorktree_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "AddWorktreeFrom",
			Handler:       _Git_AddWorktreeFrom_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "Seed",
			Handler:       _Git_Seed_Handler,
			ClientStreams: true,
		},
		{
			StreamName:    "Run",
			Handler:       _Git_Run_Handler,
			ServerStreams: true,
		},
	},
	Metadata: "bento/remenv/v1/git.proto",
}
