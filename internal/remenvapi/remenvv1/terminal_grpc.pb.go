package remenvv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

const _ = grpc.SupportPackageIsVersion9

const (
	Terminals_Create_FullMethodName = "/bento.remenv.v1.Terminals/Create"
	Terminals_Resize_FullMethodName = "/bento.remenv.v1.Terminals/Resize"
	Terminals_Close_FullMethodName  = "/bento.remenv.v1.Terminals/Close"
	Terminals_Type_FullMethodName   = "/bento.remenv.v1.Terminals/Type"
)

type TerminalsClient interface {
	Create(ctx context.Context, in *CreateTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error)
	Resize(ctx context.Context, in *ResizeTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error)
	Close(ctx context.Context, in *CloseTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error)
	Type(ctx context.Context, in *TypeRequest, opts ...grpc.CallOption) (*TypeReply, error)
}

type terminalsClient struct {
	cc grpc.ClientConnInterface
}

func NewTerminalsClient(cc grpc.ClientConnInterface) TerminalsClient {
	return &terminalsClient{cc}
}

func (c *terminalsClient) Create(ctx context.Context, in *CreateTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TerminalReply)
	err := c.cc.Invoke(ctx, Terminals_Create_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *terminalsClient) Resize(ctx context.Context, in *ResizeTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TerminalReply)
	err := c.cc.Invoke(ctx, Terminals_Resize_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *terminalsClient) Close(ctx context.Context, in *CloseTerminalRequest, opts ...grpc.CallOption) (*TerminalReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TerminalReply)
	err := c.cc.Invoke(ctx, Terminals_Close_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *terminalsClient) Type(ctx context.Context, in *TypeRequest, opts ...grpc.CallOption) (*TypeReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(TypeReply)
	err := c.cc.Invoke(ctx, Terminals_Type_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type TerminalsServer interface {
	Create(context.Context, *CreateTerminalRequest) (*TerminalReply, error)
	Resize(context.Context, *ResizeTerminalRequest) (*TerminalReply, error)
	Close(context.Context, *CloseTerminalRequest) (*TerminalReply, error)
	Type(context.Context, *TypeRequest) (*TypeReply, error)
	mustEmbedUnimplementedTerminalsServer()
}

type UnimplementedTerminalsServer struct{}

func (UnimplementedTerminalsServer) Create(context.Context, *CreateTerminalRequest) (*TerminalReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Create not implemented")
}
func (UnimplementedTerminalsServer) Resize(context.Context, *ResizeTerminalRequest) (*TerminalReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Resize not implemented")
}
func (UnimplementedTerminalsServer) Close(context.Context, *CloseTerminalRequest) (*TerminalReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Close not implemented")
}
func (UnimplementedTerminalsServer) Type(context.Context, *TypeRequest) (*TypeReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Type not implemented")
}
func (UnimplementedTerminalsServer) mustEmbedUnimplementedTerminalsServer() {}
func (UnimplementedTerminalsServer) testEmbeddedByValue()                   {}

type UnsafeTerminalsServer interface {
	mustEmbedUnimplementedTerminalsServer()
}

func RegisterTerminalsServer(s grpc.ServiceRegistrar, srv TerminalsServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Terminals_ServiceDesc, srv)
}

func _Terminals_Create_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(CreateTerminalRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TerminalsServer).Create(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Terminals_Create_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TerminalsServer).Create(ctx, req.(*CreateTerminalRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Terminals_Resize_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ResizeTerminalRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TerminalsServer).Resize(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Terminals_Resize_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TerminalsServer).Resize(ctx, req.(*ResizeTerminalRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Terminals_Close_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(CloseTerminalRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TerminalsServer).Close(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Terminals_Close_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TerminalsServer).Close(ctx, req.(*CloseTerminalRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Terminals_Type_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(TypeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TerminalsServer).Type(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Terminals_Type_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TerminalsServer).Type(ctx, req.(*TypeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

var Terminals_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Terminals",
	HandlerType: (*TerminalsServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Create",
			Handler:    _Terminals_Create_Handler,
		},
		{
			MethodName: "Resize",
			Handler:    _Terminals_Resize_Handler,
		},
		{
			MethodName: "Close",
			Handler:    _Terminals_Close_Handler,
		},
		{
			MethodName: "Type",
			Handler:    _Terminals_Type_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "bento/remenv/v1/terminal.proto",
}
