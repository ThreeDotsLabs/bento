package remenvv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

const _ = grpc.SupportPackageIsVersion9

const (
	Agents_PrepareImage_FullMethodName  = "/bento.remenv.v1.Agents/PrepareImage"
	Agents_Start_FullMethodName         = "/bento.remenv.v1.Agents/Start"
	Agents_HasClaude_FullMethodName     = "/bento.remenv.v1.Agents/HasClaude"
	Agents_HasOpencode_FullMethodName   = "/bento.remenv.v1.Agents/HasOpencode"
	Agents_ConfigFolder_FullMethodName  = "/bento.remenv.v1.Agents/ConfigFolder"
	Agents_ConfigFolders_FullMethodName = "/bento.remenv.v1.Agents/ConfigFolders"
	Agents_Ports_FullMethodName         = "/bento.remenv.v1.Agents/Ports"
	Agents_Processes_FullMethodName     = "/bento.remenv.v1.Agents/Processes"
	Agents_Verify_FullMethodName        = "/bento.remenv.v1.Agents/Verify"
	Agents_VerifyStream_FullMethodName  = "/bento.remenv.v1.Agents/VerifyStream"
	Agents_List_FullMethodName          = "/bento.remenv.v1.Agents/List"
	Agents_InstallTools_FullMethodName  = "/bento.remenv.v1.Agents/InstallTools"
	Agents_PutToolFile_FullMethodName   = "/bento.remenv.v1.Agents/PutToolFile"
)

type AgentsClient interface {
	PrepareImage(ctx context.Context, in *PrepareImageRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	Start(ctx context.Context, in *StartAgentRequest, opts ...grpc.CallOption) (*StartAgentReply, error)
	HasClaude(ctx context.Context, in *HasClaudeRequest, opts ...grpc.CallOption) (*HasClaudeReply, error)
	HasOpencode(ctx context.Context, in *HasOpencodeRequest, opts ...grpc.CallOption) (*ProgramThere, error)
	ConfigFolder(ctx context.Context, in *ConfigFolderRequest, opts ...grpc.CallOption) (*ConfigFolderReply, error)
	ConfigFolders(ctx context.Context, in *ConfigFoldersRequest, opts ...grpc.CallOption) (*ConfigFoldersReply, error)
	Ports(ctx context.Context, in *PortsRequest, opts ...grpc.CallOption) (*PortsReply, error)
	Processes(ctx context.Context, in *ProcessesRequest, opts ...grpc.CallOption) (*ProcessesReply, error)
	Verify(ctx context.Context, in *VerifyRequest, opts ...grpc.CallOption) (*VerifyReply, error)
	VerifyStream(ctx context.Context, in *VerifyRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[VerifyEvent], error)
	List(ctx context.Context, in *ListAgentsRequest, opts ...grpc.CallOption) (*ListAgentsReply, error)
	InstallTools(ctx context.Context, in *InstallToolsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error)
	PutToolFile(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[ToolFileChunk, ToolFileReply], error)
}

type agentsClient struct {
	cc grpc.ClientConnInterface
}

func NewAgentsClient(cc grpc.ClientConnInterface) AgentsClient {
	return &agentsClient{cc}
}

func (c *agentsClient) PrepareImage(ctx context.Context, in *PrepareImageRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Agents_ServiceDesc.Streams[0], Agents_PrepareImage_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[PrepareImageRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Agents_PrepareImageClient = grpc.ServerStreamingClient[Progress]

func (c *agentsClient) Start(ctx context.Context, in *StartAgentRequest, opts ...grpc.CallOption) (*StartAgentReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(StartAgentReply)
	err := c.cc.Invoke(ctx, Agents_Start_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) HasClaude(ctx context.Context, in *HasClaudeRequest, opts ...grpc.CallOption) (*HasClaudeReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(HasClaudeReply)
	err := c.cc.Invoke(ctx, Agents_HasClaude_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) HasOpencode(ctx context.Context, in *HasOpencodeRequest, opts ...grpc.CallOption) (*ProgramThere, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ProgramThere)
	err := c.cc.Invoke(ctx, Agents_HasOpencode_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) ConfigFolder(ctx context.Context, in *ConfigFolderRequest, opts ...grpc.CallOption) (*ConfigFolderReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ConfigFolderReply)
	err := c.cc.Invoke(ctx, Agents_ConfigFolder_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) ConfigFolders(ctx context.Context, in *ConfigFoldersRequest, opts ...grpc.CallOption) (*ConfigFoldersReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ConfigFoldersReply)
	err := c.cc.Invoke(ctx, Agents_ConfigFolders_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) Ports(ctx context.Context, in *PortsRequest, opts ...grpc.CallOption) (*PortsReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(PortsReply)
	err := c.cc.Invoke(ctx, Agents_Ports_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) Processes(ctx context.Context, in *ProcessesRequest, opts ...grpc.CallOption) (*ProcessesReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ProcessesReply)
	err := c.cc.Invoke(ctx, Agents_Processes_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) Verify(ctx context.Context, in *VerifyRequest, opts ...grpc.CallOption) (*VerifyReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(VerifyReply)
	err := c.cc.Invoke(ctx, Agents_Verify_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) VerifyStream(ctx context.Context, in *VerifyRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[VerifyEvent], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Agents_ServiceDesc.Streams[1], Agents_VerifyStream_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[VerifyRequest, VerifyEvent]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Agents_VerifyStreamClient = grpc.ServerStreamingClient[VerifyEvent]

func (c *agentsClient) List(ctx context.Context, in *ListAgentsRequest, opts ...grpc.CallOption) (*ListAgentsReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ListAgentsReply)
	err := c.cc.Invoke(ctx, Agents_List_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *agentsClient) InstallTools(ctx context.Context, in *InstallToolsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Progress], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Agents_ServiceDesc.Streams[2], Agents_InstallTools_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[InstallToolsRequest, Progress]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Agents_InstallToolsClient = grpc.ServerStreamingClient[Progress]

func (c *agentsClient) PutToolFile(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[ToolFileChunk, ToolFileReply], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Agents_ServiceDesc.Streams[3], Agents_PutToolFile_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ToolFileChunk, ToolFileReply]{ClientStream: stream}
	return x, nil
}

type Agents_PutToolFileClient = grpc.ClientStreamingClient[ToolFileChunk, ToolFileReply]

type AgentsServer interface {
	PrepareImage(*PrepareImageRequest, grpc.ServerStreamingServer[Progress]) error
	Start(context.Context, *StartAgentRequest) (*StartAgentReply, error)
	HasClaude(context.Context, *HasClaudeRequest) (*HasClaudeReply, error)
	HasOpencode(context.Context, *HasOpencodeRequest) (*ProgramThere, error)
	ConfigFolder(context.Context, *ConfigFolderRequest) (*ConfigFolderReply, error)
	ConfigFolders(context.Context, *ConfigFoldersRequest) (*ConfigFoldersReply, error)
	Ports(context.Context, *PortsRequest) (*PortsReply, error)
	Processes(context.Context, *ProcessesRequest) (*ProcessesReply, error)
	Verify(context.Context, *VerifyRequest) (*VerifyReply, error)
	VerifyStream(*VerifyRequest, grpc.ServerStreamingServer[VerifyEvent]) error
	List(context.Context, *ListAgentsRequest) (*ListAgentsReply, error)
	InstallTools(*InstallToolsRequest, grpc.ServerStreamingServer[Progress]) error
	PutToolFile(grpc.ClientStreamingServer[ToolFileChunk, ToolFileReply]) error
	mustEmbedUnimplementedAgentsServer()
}

type UnimplementedAgentsServer struct{}

func (UnimplementedAgentsServer) PrepareImage(*PrepareImageRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method PrepareImage not implemented")
}
func (UnimplementedAgentsServer) Start(context.Context, *StartAgentRequest) (*StartAgentReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Start not implemented")
}
func (UnimplementedAgentsServer) HasClaude(context.Context, *HasClaudeRequest) (*HasClaudeReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method HasClaude not implemented")
}
func (UnimplementedAgentsServer) HasOpencode(context.Context, *HasOpencodeRequest) (*ProgramThere, error) {
	return nil, status.Errorf(codes.Unimplemented, "method HasOpencode not implemented")
}
func (UnimplementedAgentsServer) ConfigFolder(context.Context, *ConfigFolderRequest) (*ConfigFolderReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ConfigFolder not implemented")
}
func (UnimplementedAgentsServer) ConfigFolders(context.Context, *ConfigFoldersRequest) (*ConfigFoldersReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ConfigFolders not implemented")
}
func (UnimplementedAgentsServer) Ports(context.Context, *PortsRequest) (*PortsReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Ports not implemented")
}
func (UnimplementedAgentsServer) Processes(context.Context, *ProcessesRequest) (*ProcessesReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Processes not implemented")
}
func (UnimplementedAgentsServer) Verify(context.Context, *VerifyRequest) (*VerifyReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Verify not implemented")
}
func (UnimplementedAgentsServer) VerifyStream(*VerifyRequest, grpc.ServerStreamingServer[VerifyEvent]) error {
	return status.Errorf(codes.Unimplemented, "method VerifyStream not implemented")
}
func (UnimplementedAgentsServer) List(context.Context, *ListAgentsRequest) (*ListAgentsReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method List not implemented")
}
func (UnimplementedAgentsServer) InstallTools(*InstallToolsRequest, grpc.ServerStreamingServer[Progress]) error {
	return status.Errorf(codes.Unimplemented, "method InstallTools not implemented")
}
func (UnimplementedAgentsServer) PutToolFile(grpc.ClientStreamingServer[ToolFileChunk, ToolFileReply]) error {
	return status.Errorf(codes.Unimplemented, "method PutToolFile not implemented")
}
func (UnimplementedAgentsServer) mustEmbedUnimplementedAgentsServer() {}
func (UnimplementedAgentsServer) testEmbeddedByValue()                {}

type UnsafeAgentsServer interface {
	mustEmbedUnimplementedAgentsServer()
}

func RegisterAgentsServer(s grpc.ServiceRegistrar, srv AgentsServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Agents_ServiceDesc, srv)
}

func _Agents_PrepareImage_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(PrepareImageRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AgentsServer).PrepareImage(m, &grpc.GenericServerStream[PrepareImageRequest, Progress]{ServerStream: stream})
}

type Agents_PrepareImageServer = grpc.ServerStreamingServer[Progress]

func _Agents_Start_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(StartAgentRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).Start(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_Start_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).Start(ctx, req.(*StartAgentRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_HasClaude_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(HasClaudeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).HasClaude(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_HasClaude_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).HasClaude(ctx, req.(*HasClaudeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_HasOpencode_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(HasOpencodeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).HasOpencode(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_HasOpencode_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).HasOpencode(ctx, req.(*HasOpencodeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_ConfigFolder_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ConfigFolderRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).ConfigFolder(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_ConfigFolder_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).ConfigFolder(ctx, req.(*ConfigFolderRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_ConfigFolders_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ConfigFoldersRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).ConfigFolders(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_ConfigFolders_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).ConfigFolders(ctx, req.(*ConfigFoldersRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_Ports_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(PortsRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).Ports(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_Ports_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).Ports(ctx, req.(*PortsRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_Processes_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ProcessesRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).Processes(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_Processes_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).Processes(ctx, req.(*ProcessesRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_Verify_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(VerifyRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).Verify(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_Verify_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).Verify(ctx, req.(*VerifyRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_VerifyStream_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(VerifyRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AgentsServer).VerifyStream(m, &grpc.GenericServerStream[VerifyRequest, VerifyEvent]{ServerStream: stream})
}

type Agents_VerifyStreamServer = grpc.ServerStreamingServer[VerifyEvent]

func _Agents_List_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ListAgentsRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AgentsServer).List(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Agents_List_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AgentsServer).List(ctx, req.(*ListAgentsRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Agents_InstallTools_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(InstallToolsRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AgentsServer).InstallTools(m, &grpc.GenericServerStream[InstallToolsRequest, Progress]{ServerStream: stream})
}

type Agents_InstallToolsServer = grpc.ServerStreamingServer[Progress]

func _Agents_PutToolFile_Handler(srv interface{}, stream grpc.ServerStream) error {
	return srv.(AgentsServer).PutToolFile(&grpc.GenericServerStream[ToolFileChunk, ToolFileReply]{ServerStream: stream})
}

type Agents_PutToolFileServer = grpc.ClientStreamingServer[ToolFileChunk, ToolFileReply]

var Agents_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Agents",
	HandlerType: (*AgentsServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Start",
			Handler:    _Agents_Start_Handler,
		},
		{
			MethodName: "HasClaude",
			Handler:    _Agents_HasClaude_Handler,
		},
		{
			MethodName: "HasOpencode",
			Handler:    _Agents_HasOpencode_Handler,
		},
		{
			MethodName: "ConfigFolder",
			Handler:    _Agents_ConfigFolder_Handler,
		},
		{
			MethodName: "ConfigFolders",
			Handler:    _Agents_ConfigFolders_Handler,
		},
		{
			MethodName: "Ports",
			Handler:    _Agents_Ports_Handler,
		},
		{
			MethodName: "Processes",
			Handler:    _Agents_Processes_Handler,
		},
		{
			MethodName: "Verify",
			Handler:    _Agents_Verify_Handler,
		},
		{
			MethodName: "List",
			Handler:    _Agents_List_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "PrepareImage",
			Handler:       _Agents_PrepareImage_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "VerifyStream",
			Handler:       _Agents_VerifyStream_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "InstallTools",
			Handler:       _Agents_InstallTools_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "PutToolFile",
			Handler:       _Agents_PutToolFile_Handler,
			ClientStreams: true,
		},
	},
	Metadata: "bento/remenv/v1/agents.proto",
}
