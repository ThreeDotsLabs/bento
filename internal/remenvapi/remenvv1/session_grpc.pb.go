package remenvv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

const _ = grpc.SupportPackageIsVersion9

const (
	Session_Hello_FullMethodName = "/bento.remenv.v1.Session/Hello"
)

type SessionClient interface {
	Hello(ctx context.Context, in *HelloRequest, opts ...grpc.CallOption) (*HelloReply, error)
}

type sessionClient struct {
	cc grpc.ClientConnInterface
}

func NewSessionClient(cc grpc.ClientConnInterface) SessionClient {
	return &sessionClient{cc}
}

func (c *sessionClient) Hello(ctx context.Context, in *HelloRequest, opts ...grpc.CallOption) (*HelloReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(HelloReply)
	err := c.cc.Invoke(ctx, Session_Hello_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type SessionServer interface {
	Hello(context.Context, *HelloRequest) (*HelloReply, error)
	mustEmbedUnimplementedSessionServer()
}

type UnimplementedSessionServer struct{}

func (UnimplementedSessionServer) Hello(context.Context, *HelloRequest) (*HelloReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Hello not implemented")
}
func (UnimplementedSessionServer) mustEmbedUnimplementedSessionServer() {}
func (UnimplementedSessionServer) testEmbeddedByValue()                 {}

type UnsafeSessionServer interface {
	mustEmbedUnimplementedSessionServer()
}

func RegisterSessionServer(s grpc.ServiceRegistrar, srv SessionServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Session_ServiceDesc, srv)
}

func _Session_Hello_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(HelloRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(SessionServer).Hello(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Session_Hello_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(SessionServer).Hello(ctx, req.(*HelloRequest))
	}
	return interceptor(ctx, in, info, handler)
}

var Session_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Session",
	HandlerType: (*SessionServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Hello",
			Handler:    _Session_Hello_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "bento/remenv/v1/session.proto",
}

const (
	RemEnv_Stats_FullMethodName         = "/bento.remenv.v1.RemEnv/Stats"
	RemEnv_Listening_FullMethodName     = "/bento.remenv.v1.RemEnv/Listening"
	RemEnv_DiskUse_FullMethodName       = "/bento.remenv.v1.RemEnv/DiskUse"
	RemEnv_FreeUpSpace_FullMethodName   = "/bento.remenv.v1.RemEnv/FreeUpSpace"
	RemEnv_Compose_FullMethodName       = "/bento.remenv.v1.RemEnv/Compose"
	RemEnv_ComposeStop_FullMethodName   = "/bento.remenv.v1.RemEnv/ComposeStop"
	RemEnv_ComposeList_FullMethodName   = "/bento.remenv.v1.RemEnv/ComposeList"
	RemEnv_ComposeRun_FullMethodName    = "/bento.remenv.v1.RemEnv/ComposeRun"
	RemEnv_HandOver_FullMethodName      = "/bento.remenv.v1.RemEnv/HandOver"
	RemEnv_InstallDocker_FullMethodName = "/bento.remenv.v1.RemEnv/InstallDocker"
	RemEnv_RemoveDocker_FullMethodName  = "/bento.remenv.v1.RemEnv/RemoveDocker"
	RemEnv_Probe_FullMethodName         = "/bento.remenv.v1.RemEnv/Probe"
	RemEnv_Stop_FullMethodName          = "/bento.remenv.v1.RemEnv/Stop"
)

type RemEnvClient interface {
	Stats(ctx context.Context, in *StatsRequest, opts ...grpc.CallOption) (*RemEnvStats, error)
	Listening(ctx context.Context, in *ListeningRequest, opts ...grpc.CallOption) (*ListeningReply, error)
	DiskUse(ctx context.Context, in *DiskUseRequest, opts ...grpc.CallOption) (*DiskUseReply, error)
	FreeUpSpace(ctx context.Context, in *DiskUseRequest, opts ...grpc.CallOption) (*DiskUseReply, error)
	Compose(ctx context.Context, in *ComposeRequest, opts ...grpc.CallOption) (*ComposeReply, error)
	ComposeStop(ctx context.Context, in *ComposeRequest, opts ...grpc.CallOption) (*ComposeReply, error)
	ComposeList(ctx context.Context, in *ComposeListRequest, opts ...grpc.CallOption) (*ComposeListReply, error)
	ComposeRun(ctx context.Context, in *ComposeRunRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ComposeRunLine], error)
	HandOver(ctx context.Context, in *HandOverRequest, opts ...grpc.CallOption) (*HandOverReply, error)
	InstallDocker(ctx context.Context, in *InstallDockerRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	RemoveDocker(ctx context.Context, in *RemoveDockerRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	Probe(ctx context.Context, in *ProbeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ProbeStep], error)
	Stop(ctx context.Context, in *StopRequest, opts ...grpc.CallOption) (*StopReply, error)
}

type remEnvClient struct {
	cc grpc.ClientConnInterface
}

func NewRemEnvClient(cc grpc.ClientConnInterface) RemEnvClient {
	return &remEnvClient{cc}
}

func (c *remEnvClient) Stats(ctx context.Context, in *StatsRequest, opts ...grpc.CallOption) (*RemEnvStats, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(RemEnvStats)
	err := c.cc.Invoke(ctx, RemEnv_Stats_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) Listening(ctx context.Context, in *ListeningRequest, opts ...grpc.CallOption) (*ListeningReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ListeningReply)
	err := c.cc.Invoke(ctx, RemEnv_Listening_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) DiskUse(ctx context.Context, in *DiskUseRequest, opts ...grpc.CallOption) (*DiskUseReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(DiskUseReply)
	err := c.cc.Invoke(ctx, RemEnv_DiskUse_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) FreeUpSpace(ctx context.Context, in *DiskUseRequest, opts ...grpc.CallOption) (*DiskUseReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(DiskUseReply)
	err := c.cc.Invoke(ctx, RemEnv_FreeUpSpace_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) Compose(ctx context.Context, in *ComposeRequest, opts ...grpc.CallOption) (*ComposeReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ComposeReply)
	err := c.cc.Invoke(ctx, RemEnv_Compose_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) ComposeStop(ctx context.Context, in *ComposeRequest, opts ...grpc.CallOption) (*ComposeReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ComposeReply)
	err := c.cc.Invoke(ctx, RemEnv_ComposeStop_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) ComposeList(ctx context.Context, in *ComposeListRequest, opts ...grpc.CallOption) (*ComposeListReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ComposeListReply)
	err := c.cc.Invoke(ctx, RemEnv_ComposeList_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) ComposeRun(ctx context.Context, in *ComposeRunRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ComposeRunLine], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &RemEnv_ServiceDesc.Streams[0], RemEnv_ComposeRun_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ComposeRunRequest, ComposeRunLine]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type RemEnv_ComposeRunClient = grpc.ServerStreamingClient[ComposeRunLine]

func (c *remEnvClient) HandOver(ctx context.Context, in *HandOverRequest, opts ...grpc.CallOption) (*HandOverReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(HandOverReply)
	err := c.cc.Invoke(ctx, RemEnv_HandOver_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *remEnvClient) InstallDocker(ctx context.Context, in *InstallDockerRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &RemEnv_ServiceDesc.Streams[1], RemEnv_InstallDocker_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[InstallDockerRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type RemEnv_InstallDockerClient = grpc.ServerStreamingClient[Progress]

func (c *remEnvClient) RemoveDocker(ctx context.Context, in *RemoveDockerRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &RemEnv_ServiceDesc.Streams[2], RemEnv_RemoveDocker_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[RemoveDockerRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type RemEnv_RemoveDockerClient = grpc.ServerStreamingClient[Progress]

func (c *remEnvClient) Probe(ctx context.Context, in *ProbeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ProbeStep], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &RemEnv_ServiceDesc.Streams[3], RemEnv_Probe_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ProbeRequest, ProbeStep]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type RemEnv_ProbeClient = grpc.ServerStreamingClient[ProbeStep]

func (c *remEnvClient) Stop(ctx context.Context, in *StopRequest, opts ...grpc.CallOption) (*StopReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(StopReply)
	err := c.cc.Invoke(ctx, RemEnv_Stop_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type RemEnvServer interface {
	Stats(context.Context, *StatsRequest) (*RemEnvStats, error)
	Listening(context.Context, *ListeningRequest) (*ListeningReply, error)
	DiskUse(context.Context, *DiskUseRequest) (*DiskUseReply, error)
	FreeUpSpace(context.Context, *DiskUseRequest) (*DiskUseReply, error)
	Compose(context.Context, *ComposeRequest) (*ComposeReply, error)
	ComposeStop(context.Context, *ComposeRequest) (*ComposeReply, error)
	ComposeList(context.Context, *ComposeListRequest) (*ComposeListReply, error)
	ComposeRun(*ComposeRunRequest, grpc.ServerStreamingServer[ComposeRunLine]) error
	HandOver(context.Context, *HandOverRequest) (*HandOverReply, error)
	InstallDocker(*InstallDockerRequest, grpc.ServerStreamingServer[Progress]) error
	RemoveDocker(*RemoveDockerRequest, grpc.ServerStreamingServer[Progress]) error
	Probe(*ProbeRequest, grpc.ServerStreamingServer[ProbeStep]) error
	Stop(context.Context, *StopRequest) (*StopReply, error)
	mustEmbedUnimplementedRemEnvServer()
}

type UnimplementedRemEnvServer struct{}

func (UnimplementedRemEnvServer) Stats(context.Context, *StatsRequest) (*RemEnvStats, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Stats not implemented")
}
func (UnimplementedRemEnvServer) Listening(context.Context, *ListeningRequest) (*ListeningReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Listening not implemented")
}
func (UnimplementedRemEnvServer) DiskUse(context.Context, *DiskUseRequest) (*DiskUseReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DiskUse not implemented")
}
func (UnimplementedRemEnvServer) FreeUpSpace(context.Context, *DiskUseRequest) (*DiskUseReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method FreeUpSpace not implemented")
}
func (UnimplementedRemEnvServer) Compose(context.Context, *ComposeRequest) (*ComposeReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Compose not implemented")
}
func (UnimplementedRemEnvServer) ComposeStop(context.Context, *ComposeRequest) (*ComposeReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ComposeStop not implemented")
}
func (UnimplementedRemEnvServer) ComposeList(context.Context, *ComposeListRequest) (*ComposeListReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ComposeList not implemented")
}
func (UnimplementedRemEnvServer) ComposeRun(*ComposeRunRequest, grpc.ServerStreamingServer[ComposeRunLine]) error {
	return status.Errorf(codes.Unimplemented, "method ComposeRun not implemented")
}
func (UnimplementedRemEnvServer) HandOver(context.Context, *HandOverRequest) (*HandOverReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method HandOver not implemented")
}
func (UnimplementedRemEnvServer) InstallDocker(*InstallDockerRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method InstallDocker not implemented")
}
func (UnimplementedRemEnvServer) RemoveDocker(*RemoveDockerRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method RemoveDocker not implemented")
}
func (UnimplementedRemEnvServer) Probe(*ProbeRequest, grpc.ServerStreamingServer[ProbeStep]) error {
	return status.Errorf(codes.Unimplemented, "method Probe not implemented")
}
func (UnimplementedRemEnvServer) Stop(context.Context, *StopRequest) (*StopReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Stop not implemented")
}
func (UnimplementedRemEnvServer) mustEmbedUnimplementedRemEnvServer() {}
func (UnimplementedRemEnvServer) testEmbeddedByValue()                {}

type UnsafeRemEnvServer interface {
	mustEmbedUnimplementedRemEnvServer()
}

func RegisterRemEnvServer(s grpc.ServiceRegistrar, srv RemEnvServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&RemEnv_ServiceDesc, srv)
}

func _RemEnv_Stats_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(StatsRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).Stats(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_Stats_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).Stats(ctx, req.(*StatsRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_Listening_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ListeningRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).Listening(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_Listening_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).Listening(ctx, req.(*ListeningRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_DiskUse_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(DiskUseRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).DiskUse(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_DiskUse_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).DiskUse(ctx, req.(*DiskUseRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_FreeUpSpace_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(DiskUseRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).FreeUpSpace(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_FreeUpSpace_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).FreeUpSpace(ctx, req.(*DiskUseRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_Compose_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ComposeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).Compose(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_Compose_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).Compose(ctx, req.(*ComposeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_ComposeStop_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ComposeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).ComposeStop(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_ComposeStop_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).ComposeStop(ctx, req.(*ComposeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_ComposeList_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ComposeListRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).ComposeList(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_ComposeList_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).ComposeList(ctx, req.(*ComposeListRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_ComposeRun_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ComposeRunRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(RemEnvServer).ComposeRun(m, &grpc.GenericServerStream[ComposeRunRequest, ComposeRunLine]{ServerStream: stream})
}

type RemEnv_ComposeRunServer = grpc.ServerStreamingServer[ComposeRunLine]

func _RemEnv_HandOver_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(HandOverRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).HandOver(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_HandOver_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).HandOver(ctx, req.(*HandOverRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _RemEnv_InstallDocker_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(InstallDockerRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(RemEnvServer).InstallDocker(m, &grpc.GenericServerStream[InstallDockerRequest, Progress]{ServerStream: stream})
}

type RemEnv_InstallDockerServer = grpc.ServerStreamingServer[Progress]

func _RemEnv_RemoveDocker_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(RemoveDockerRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(RemEnvServer).RemoveDocker(m, &grpc.GenericServerStream[RemoveDockerRequest, Progress]{ServerStream: stream})
}

type RemEnv_RemoveDockerServer = grpc.ServerStreamingServer[Progress]

func _RemEnv_Probe_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ProbeRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(RemEnvServer).Probe(m, &grpc.GenericServerStream[ProbeRequest, ProbeStep]{ServerStream: stream})
}

type RemEnv_ProbeServer = grpc.ServerStreamingServer[ProbeStep]

func _RemEnv_Stop_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(StopRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(RemEnvServer).Stop(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: RemEnv_Stop_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(RemEnvServer).Stop(ctx, req.(*StopRequest))
	}
	return interceptor(ctx, in, info, handler)
}

var RemEnv_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.RemEnv",
	HandlerType: (*RemEnvServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Stats",
			Handler:    _RemEnv_Stats_Handler,
		},
		{
			MethodName: "Listening",
			Handler:    _RemEnv_Listening_Handler,
		},
		{
			MethodName: "DiskUse",
			Handler:    _RemEnv_DiskUse_Handler,
		},
		{
			MethodName: "FreeUpSpace",
			Handler:    _RemEnv_FreeUpSpace_Handler,
		},
		{
			MethodName: "Compose",
			Handler:    _RemEnv_Compose_Handler,
		},
		{
			MethodName: "ComposeStop",
			Handler:    _RemEnv_ComposeStop_Handler,
		},
		{
			MethodName: "ComposeList",
			Handler:    _RemEnv_ComposeList_Handler,
		},
		{
			MethodName: "HandOver",
			Handler:    _RemEnv_HandOver_Handler,
		},
		{
			MethodName: "Stop",
			Handler:    _RemEnv_Stop_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "ComposeRun",
			Handler:       _RemEnv_ComposeRun_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "InstallDocker",
			Handler:       _RemEnv_InstallDocker_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "RemoveDocker",
			Handler:       _RemEnv_RemoveDocker_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "Probe",
			Handler:       _RemEnv_Probe_Handler,
			ServerStreams: true,
		},
	},
	Metadata: "bento/remenv/v1/session.proto",
}

const (
	Accounts_PutToken_FullMethodName           = "/bento.remenv.v1.Accounts/PutToken"
	Accounts_GetTokenState_FullMethodName      = "/bento.remenv.v1.Accounts/GetTokenState"
	Accounts_ForgetToken_FullMethodName        = "/bento.remenv.v1.Accounts/ForgetToken"
	Accounts_PutKey_FullMethodName             = "/bento.remenv.v1.Accounts/PutKey"
	Accounts_ForgetKey_FullMethodName          = "/bento.remenv.v1.Accounts/ForgetKey"
	Accounts_HeldKeys_FullMethodName           = "/bento.remenv.v1.Accounts/HeldKeys"
	Accounts_TakeBack_FullMethodName           = "/bento.remenv.v1.Accounts/TakeBack"
	Accounts_LetBack_FullMethodName            = "/bento.remenv.v1.Accounts/LetBack"
	Accounts_TakenBackList_FullMethodName      = "/bento.remenv.v1.Accounts/TakenBackList"
	Accounts_WatchKeys_FullMethodName          = "/bento.remenv.v1.Accounts/WatchKeys"
	Accounts_WatchUsage_FullMethodName         = "/bento.remenv.v1.Accounts/WatchUsage"
	Accounts_TakeUsage_FullMethodName          = "/bento.remenv.v1.Accounts/TakeUsage"
	Accounts_SetAllowance_FullMethodName       = "/bento.remenv.v1.Accounts/SetAllowance"
	Accounts_ClaudeSignIn_FullMethodName       = "/bento.remenv.v1.Accounts/ClaudeSignIn"
	Accounts_ClaudeSignInStatus_FullMethodName = "/bento.remenv.v1.Accounts/ClaudeSignInStatus"
)

type AccountsClient interface {
	PutToken(ctx context.Context, in *PutTokenRequest, opts ...grpc.CallOption) (*TokenState, error)
	GetTokenState(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TokenState, error)
	ForgetToken(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TokenState, error)
	PutKey(ctx context.Context, in *PutKeyRequest, opts ...grpc.CallOption) (*KeysHeld, error)
	ForgetKey(ctx context.Context, in *KeyRequest, opts ...grpc.CallOption) (*KeysHeld, error)
	HeldKeys(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*KeysHeld, error)
	TakeBack(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TakenBack, error)
	LetBack(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TakenBack, error)
	TakenBackList(ctx context.Context, in *TakenBackRequest, opts ...grpc.CallOption) (*TakenBack, error)
	WatchKeys(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[KeyRenewed], error)
	WatchUsage(ctx context.Context, in *UsageFrom, opts ...grpc.CallOption) (grpc.ServerStreamingClient[UsageReport], error)
	TakeUsage(ctx context.Context, in *UsageFrom, opts ...grpc.CallOption) (*UsageTaken, error)
	SetAllowance(ctx context.Context, in *Allowance, opts ...grpc.CallOption) (*AllowanceSet, error)
	ClaudeSignIn(ctx context.Context, in *ClaudeSignInRequest, opts ...grpc.CallOption) (*ClaudeSignInReply, error)
	ClaudeSignInStatus(ctx context.Context, in *ClaudeSignInRequest, opts ...grpc.CallOption) (*ClaudeSignInStatusReply, error)
}

type accountsClient struct {
	cc grpc.ClientConnInterface
}

func NewAccountsClient(cc grpc.ClientConnInterface) AccountsClient {
	return &accountsClient{cc}
}

func (c *accountsClient) PutToken(ctx context.Context, in *PutTokenRequest, opts ...grpc.CallOption) (*TokenState, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TokenState)
	err := c.cc.Invoke(ctx, Accounts_PutToken_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) GetTokenState(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TokenState, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TokenState)
	err := c.cc.Invoke(ctx, Accounts_GetTokenState_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) ForgetToken(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TokenState, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TokenState)
	err := c.cc.Invoke(ctx, Accounts_ForgetToken_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) PutKey(ctx context.Context, in *PutKeyRequest, opts ...grpc.CallOption) (*KeysHeld, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(KeysHeld)
	err := c.cc.Invoke(ctx, Accounts_PutKey_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) ForgetKey(ctx context.Context, in *KeyRequest, opts ...grpc.CallOption) (*KeysHeld, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(KeysHeld)
	err := c.cc.Invoke(ctx, Accounts_ForgetKey_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) HeldKeys(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*KeysHeld, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(KeysHeld)
	err := c.cc.Invoke(ctx, Accounts_HeldKeys_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) TakeBack(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TakenBack, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TakenBack)
	err := c.cc.Invoke(ctx, Accounts_TakeBack_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) LetBack(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (*TakenBack, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TakenBack)
	err := c.cc.Invoke(ctx, Accounts_LetBack_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) TakenBackList(ctx context.Context, in *TakenBackRequest, opts ...grpc.CallOption) (*TakenBack, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TakenBack)
	err := c.cc.Invoke(ctx, Accounts_TakenBackList_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) WatchKeys(ctx context.Context, in *TokenStateRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[KeyRenewed], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Accounts_ServiceDesc.Streams[0], Accounts_WatchKeys_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[TokenStateRequest, KeyRenewed]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Accounts_WatchKeysClient = grpc.ServerStreamingClient[KeyRenewed]

func (c *accountsClient) WatchUsage(ctx context.Context, in *UsageFrom, opts ...grpc.CallOption) (grpc.ServerStreamingClient[UsageReport], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Accounts_ServiceDesc.Streams[1], Accounts_WatchUsage_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[UsageFrom, UsageReport]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Accounts_WatchUsageClient = grpc.ServerStreamingClient[UsageReport]

func (c *accountsClient) TakeUsage(ctx context.Context, in *UsageFrom, opts ...grpc.CallOption) (*UsageTaken, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(UsageTaken)
	err := c.cc.Invoke(ctx, Accounts_TakeUsage_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) SetAllowance(ctx context.Context, in *Allowance, opts ...grpc.CallOption) (*AllowanceSet, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(AllowanceSet)
	err := c.cc.Invoke(ctx, Accounts_SetAllowance_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) ClaudeSignIn(ctx context.Context, in *ClaudeSignInRequest, opts ...grpc.CallOption) (*ClaudeSignInReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ClaudeSignInReply)
	err := c.cc.Invoke(ctx, Accounts_ClaudeSignIn_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *accountsClient) ClaudeSignInStatus(ctx context.Context, in *ClaudeSignInRequest, opts ...grpc.CallOption) (*ClaudeSignInStatusReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ClaudeSignInStatusReply)
	err := c.cc.Invoke(ctx, Accounts_ClaudeSignInStatus_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type AccountsServer interface {
	PutToken(context.Context, *PutTokenRequest) (*TokenState, error)
	GetTokenState(context.Context, *TokenStateRequest) (*TokenState, error)
	ForgetToken(context.Context, *TokenStateRequest) (*TokenState, error)
	PutKey(context.Context, *PutKeyRequest) (*KeysHeld, error)
	ForgetKey(context.Context, *KeyRequest) (*KeysHeld, error)
	HeldKeys(context.Context, *TokenStateRequest) (*KeysHeld, error)
	TakeBack(context.Context, *TokenStateRequest) (*TakenBack, error)
	LetBack(context.Context, *TokenStateRequest) (*TakenBack, error)
	TakenBackList(context.Context, *TakenBackRequest) (*TakenBack, error)
	WatchKeys(*TokenStateRequest, grpc.ServerStreamingServer[KeyRenewed]) error
	WatchUsage(*UsageFrom, grpc.ServerStreamingServer[UsageReport]) error
	TakeUsage(context.Context, *UsageFrom) (*UsageTaken, error)
	SetAllowance(context.Context, *Allowance) (*AllowanceSet, error)
	ClaudeSignIn(context.Context, *ClaudeSignInRequest) (*ClaudeSignInReply, error)
	ClaudeSignInStatus(context.Context, *ClaudeSignInRequest) (*ClaudeSignInStatusReply, error)
	mustEmbedUnimplementedAccountsServer()
}

type UnimplementedAccountsServer struct{}

func (UnimplementedAccountsServer) PutToken(context.Context, *PutTokenRequest) (*TokenState, error) {
	return nil, status.Errorf(codes.Unimplemented, "method PutToken not implemented")
}
func (UnimplementedAccountsServer) GetTokenState(context.Context, *TokenStateRequest) (*TokenState, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetTokenState not implemented")
}
func (UnimplementedAccountsServer) ForgetToken(context.Context, *TokenStateRequest) (*TokenState, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ForgetToken not implemented")
}
func (UnimplementedAccountsServer) PutKey(context.Context, *PutKeyRequest) (*KeysHeld, error) {
	return nil, status.Errorf(codes.Unimplemented, "method PutKey not implemented")
}
func (UnimplementedAccountsServer) ForgetKey(context.Context, *KeyRequest) (*KeysHeld, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ForgetKey not implemented")
}
func (UnimplementedAccountsServer) HeldKeys(context.Context, *TokenStateRequest) (*KeysHeld, error) {
	return nil, status.Errorf(codes.Unimplemented, "method HeldKeys not implemented")
}
func (UnimplementedAccountsServer) TakeBack(context.Context, *TokenStateRequest) (*TakenBack, error) {
	return nil, status.Errorf(codes.Unimplemented, "method TakeBack not implemented")
}
func (UnimplementedAccountsServer) LetBack(context.Context, *TokenStateRequest) (*TakenBack, error) {
	return nil, status.Errorf(codes.Unimplemented, "method LetBack not implemented")
}
func (UnimplementedAccountsServer) TakenBackList(context.Context, *TakenBackRequest) (*TakenBack, error) {
	return nil, status.Errorf(codes.Unimplemented, "method TakenBackList not implemented")
}
func (UnimplementedAccountsServer) WatchKeys(*TokenStateRequest, grpc.ServerStreamingServer[KeyRenewed]) error {
	return status.Errorf(codes.Unimplemented, "method WatchKeys not implemented")
}
func (UnimplementedAccountsServer) WatchUsage(*UsageFrom, grpc.ServerStreamingServer[UsageReport]) error {
	return status.Errorf(codes.Unimplemented, "method WatchUsage not implemented")
}
func (UnimplementedAccountsServer) TakeUsage(context.Context, *UsageFrom) (*UsageTaken, error) {
	return nil, status.Errorf(codes.Unimplemented, "method TakeUsage not implemented")
}
func (UnimplementedAccountsServer) SetAllowance(context.Context, *Allowance) (*AllowanceSet, error) {
	return nil, status.Errorf(codes.Unimplemented, "method SetAllowance not implemented")
}
func (UnimplementedAccountsServer) ClaudeSignIn(context.Context, *ClaudeSignInRequest) (*ClaudeSignInReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ClaudeSignIn not implemented")
}
func (UnimplementedAccountsServer) ClaudeSignInStatus(context.Context, *ClaudeSignInRequest) (*ClaudeSignInStatusReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ClaudeSignInStatus not implemented")
}
func (UnimplementedAccountsServer) mustEmbedUnimplementedAccountsServer() {}
func (UnimplementedAccountsServer) testEmbeddedByValue()                  {}

type UnsafeAccountsServer interface {
	mustEmbedUnimplementedAccountsServer()
}

func RegisterAccountsServer(s grpc.ServiceRegistrar, srv AccountsServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Accounts_ServiceDesc, srv)
}

func _Accounts_PutToken_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(PutTokenRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).PutToken(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_PutToken_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).PutToken(ctx, req.(*PutTokenRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_GetTokenState_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TokenStateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).GetTokenState(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_GetTokenState_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).GetTokenState(ctx, req.(*TokenStateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_ForgetToken_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TokenStateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).ForgetToken(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_ForgetToken_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).ForgetToken(ctx, req.(*TokenStateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_PutKey_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(PutKeyRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).PutKey(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_PutKey_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).PutKey(ctx, req.(*PutKeyRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_ForgetKey_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(KeyRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).ForgetKey(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_ForgetKey_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).ForgetKey(ctx, req.(*KeyRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_HeldKeys_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TokenStateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).HeldKeys(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_HeldKeys_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).HeldKeys(ctx, req.(*TokenStateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_TakeBack_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TokenStateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).TakeBack(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_TakeBack_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).TakeBack(ctx, req.(*TokenStateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_LetBack_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TokenStateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).LetBack(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_LetBack_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).LetBack(ctx, req.(*TokenStateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_TakenBackList_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TakenBackRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).TakenBackList(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_TakenBackList_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).TakenBackList(ctx, req.(*TakenBackRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_WatchKeys_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(TokenStateRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AccountsServer).WatchKeys(m, &grpc.GenericServerStream[TokenStateRequest, KeyRenewed]{ServerStream: stream})
}

type Accounts_WatchKeysServer = grpc.ServerStreamingServer[KeyRenewed]

func _Accounts_WatchUsage_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(UsageFrom)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AccountsServer).WatchUsage(m, &grpc.GenericServerStream[UsageFrom, UsageReport]{ServerStream: stream})
}

type Accounts_WatchUsageServer = grpc.ServerStreamingServer[UsageReport]

func _Accounts_TakeUsage_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(UsageFrom)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).TakeUsage(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_TakeUsage_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).TakeUsage(ctx, req.(*UsageFrom))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_SetAllowance_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(Allowance)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).SetAllowance(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_SetAllowance_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).SetAllowance(ctx, req.(*Allowance))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_ClaudeSignIn_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ClaudeSignInRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).ClaudeSignIn(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_ClaudeSignIn_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).ClaudeSignIn(ctx, req.(*ClaudeSignInRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Accounts_ClaudeSignInStatus_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ClaudeSignInRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AccountsServer).ClaudeSignInStatus(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Accounts_ClaudeSignInStatus_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AccountsServer).ClaudeSignInStatus(ctx, req.(*ClaudeSignInRequest))
	}
	return interceptor(ctx, in, info, handler)
}

var Accounts_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Accounts",
	HandlerType: (*AccountsServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "PutToken",
			Handler:    _Accounts_PutToken_Handler,
		},
		{
			MethodName: "GetTokenState",
			Handler:    _Accounts_GetTokenState_Handler,
		},
		{
			MethodName: "ForgetToken",
			Handler:    _Accounts_ForgetToken_Handler,
		},
		{
			MethodName: "PutKey",
			Handler:    _Accounts_PutKey_Handler,
		},
		{
			MethodName: "ForgetKey",
			Handler:    _Accounts_ForgetKey_Handler,
		},
		{
			MethodName: "HeldKeys",
			Handler:    _Accounts_HeldKeys_Handler,
		},
		{
			MethodName: "TakeBack",
			Handler:    _Accounts_TakeBack_Handler,
		},
		{
			MethodName: "LetBack",
			Handler:    _Accounts_LetBack_Handler,
		},
		{
			MethodName: "TakenBackList",
			Handler:    _Accounts_TakenBackList_Handler,
		},
		{
			MethodName: "TakeUsage",
			Handler:    _Accounts_TakeUsage_Handler,
		},
		{
			MethodName: "SetAllowance",
			Handler:    _Accounts_SetAllowance_Handler,
		},
		{
			MethodName: "ClaudeSignIn",
			Handler:    _Accounts_ClaudeSignIn_Handler,
		},
		{
			MethodName: "ClaudeSignInStatus",
			Handler:    _Accounts_ClaudeSignInStatus_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "WatchKeys",
			Handler:       _Accounts_WatchKeys_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "WatchUsage",
			Handler:       _Accounts_WatchUsage_Handler,
			ServerStreams: true,
		},
	},
	Metadata: "bento/remenv/v1/session.proto",
}
