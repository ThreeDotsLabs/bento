package remenvv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

const _ = grpc.SupportPackageIsVersion9

const (
	Files_Read_FullMethodName            = "/bento.remenv.v1.Files/Read"
	Files_Write_FullMethodName           = "/bento.remenv.v1.Files/Write"
	Files_WriteCompressed_FullMethodName = "/bento.remenv.v1.Files/WriteCompressed"
	Files_Stat_FullMethodName            = "/bento.remenv.v1.Files/Stat"
	Files_List_FullMethodName            = "/bento.remenv.v1.Files/List"
	Files_MakeDir_FullMethodName         = "/bento.remenv.v1.Files/MakeDir"
	Files_Remove_FullMethodName          = "/bento.remenv.v1.Files/Remove"
	Files_RemoveNoFollow_FullMethodName  = "/bento.remenv.v1.Files/RemoveNoFollow"
	Files_Rename_FullMethodName          = "/bento.remenv.v1.Files/Rename"
	Files_Fenced_FullMethodName          = "/bento.remenv.v1.Files/Fenced"
	Files_Roots_FullMethodName           = "/bento.remenv.v1.Files/Roots"
	Files_ReadMany_FullMethodName        = "/bento.remenv.v1.Files/ReadMany"
	Files_Watch_FullMethodName           = "/bento.remenv.v1.Files/Watch"
)

type FilesClient interface {
	Read(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileData, error)
	Write(ctx context.Context, in *WriteFileRequest, opts ...grpc.CallOption) (*FileInfo, error)
	WriteCompressed(ctx context.Context, in *WriteFileRequest, opts ...grpc.CallOption) (*FileInfo, error)
	Stat(ctx context.Context, in *StatRequest, opts ...grpc.CallOption) (*FileInfo, error)
	List(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileList, error)
	MakeDir(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileInfo, error)
	Remove(ctx context.Context, in *RemoveFileRequest, opts ...grpc.CallOption) (*FilePath, error)
	RemoveNoFollow(ctx context.Context, in *RemoveNoFollowRequest, opts ...grpc.CallOption) (*FilePath, error)
	Rename(ctx context.Context, in *RenameFileRequest, opts ...grpc.CallOption) (*FileInfo, error)
	Fenced(ctx context.Context, in *FencedRequest, opts ...grpc.CallOption) (*FencedReply, error)
	Roots(ctx context.Context, in *RootsRequest, opts ...grpc.CallOption) (*RootsReply, error)
	ReadMany(ctx context.Context, in *ReadManyRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ManyFile], error)
	Watch(ctx context.Context, in *WatchRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[WatchBatch], error)
}

type filesClient struct {
	cc grpc.ClientConnInterface
}

func NewFilesClient(cc grpc.ClientConnInterface) FilesClient {
	return &filesClient{cc}
}

func (c *filesClient) Read(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileData, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileData)
	err := c.cc.Invoke(ctx, Files_Read_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Write(ctx context.Context, in *WriteFileRequest, opts ...grpc.CallOption) (*FileInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileInfo)
	err := c.cc.Invoke(ctx, Files_Write_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) WriteCompressed(ctx context.Context, in *WriteFileRequest, opts ...grpc.CallOption) (*FileInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileInfo)
	err := c.cc.Invoke(ctx, Files_WriteCompressed_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Stat(ctx context.Context, in *StatRequest, opts ...grpc.CallOption) (*FileInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileInfo)
	err := c.cc.Invoke(ctx, Files_Stat_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) List(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileList, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileList)
	err := c.cc.Invoke(ctx, Files_List_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) MakeDir(ctx context.Context, in *FilePath, opts ...grpc.CallOption) (*FileInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileInfo)
	err := c.cc.Invoke(ctx, Files_MakeDir_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Remove(ctx context.Context, in *RemoveFileRequest, opts ...grpc.CallOption) (*FilePath, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FilePath)
	err := c.cc.Invoke(ctx, Files_Remove_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) RemoveNoFollow(ctx context.Context, in *RemoveNoFollowRequest, opts ...grpc.CallOption) (*FilePath, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FilePath)
	err := c.cc.Invoke(ctx, Files_RemoveNoFollow_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Rename(ctx context.Context, in *RenameFileRequest, opts ...grpc.CallOption) (*FileInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FileInfo)
	err := c.cc.Invoke(ctx, Files_Rename_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Fenced(ctx context.Context, in *FencedRequest, opts ...grpc.CallOption) (*FencedReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(FencedReply)
	err := c.cc.Invoke(ctx, Files_Fenced_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) Roots(ctx context.Context, in *RootsRequest, opts ...grpc.CallOption) (*RootsReply, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(RootsReply)
	err := c.cc.Invoke(ctx, Files_Roots_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *filesClient) ReadMany(ctx context.Context, in *ReadManyRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ManyFile], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Files_ServiceDesc.Streams[0], Files_ReadMany_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ReadManyRequest, ManyFile]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Files_ReadManyClient = grpc.ServerStreamingClient[ManyFile]

func (c *filesClient) Watch(ctx context.Context, in *WatchRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[WatchBatch], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Files_ServiceDesc.Streams[1], Files_Watch_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[WatchRequest, WatchBatch]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

type Files_WatchClient = grpc.ServerStreamingClient[WatchBatch]

type FilesServer interface {
	Read(context.Context, *FilePath) (*FileData, error)
	Write(context.Context, *WriteFileRequest) (*FileInfo, error)
	WriteCompressed(context.Context, *WriteFileRequest) (*FileInfo, error)
	Stat(context.Context, *StatRequest) (*FileInfo, error)
	List(context.Context, *FilePath) (*FileList, error)
	MakeDir(context.Context, *FilePath) (*FileInfo, error)
	Remove(context.Context, *RemoveFileRequest) (*FilePath, error)
	RemoveNoFollow(context.Context, *RemoveNoFollowRequest) (*FilePath, error)
	Rename(context.Context, *RenameFileRequest) (*FileInfo, error)
	Fenced(context.Context, *FencedRequest) (*FencedReply, error)
	Roots(context.Context, *RootsRequest) (*RootsReply, error)
	ReadMany(*ReadManyRequest, grpc.ServerStreamingServer[ManyFile]) error
	Watch(*WatchRequest, grpc.ServerStreamingServer[WatchBatch]) error
	mustEmbedUnimplementedFilesServer()
}

type UnimplementedFilesServer struct{}

func (UnimplementedFilesServer) Read(context.Context, *FilePath) (*FileData, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Read not implemented")
}
func (UnimplementedFilesServer) Write(context.Context, *WriteFileRequest) (*FileInfo, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Write not implemented")
}
func (UnimplementedFilesServer) WriteCompressed(context.Context, *WriteFileRequest) (*FileInfo, error) {
	return nil, status.Errorf(codes.Unimplemented, "method WriteCompressed not implemented")
}
func (UnimplementedFilesServer) Stat(context.Context, *StatRequest) (*FileInfo, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Stat not implemented")
}
func (UnimplementedFilesServer) List(context.Context, *FilePath) (*FileList, error) {
	return nil, status.Errorf(codes.Unimplemented, "method List not implemented")
}
func (UnimplementedFilesServer) MakeDir(context.Context, *FilePath) (*FileInfo, error) {
	return nil, status.Errorf(codes.Unimplemented, "method MakeDir not implemented")
}
func (UnimplementedFilesServer) Remove(context.Context, *RemoveFileRequest) (*FilePath, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Remove not implemented")
}
func (UnimplementedFilesServer) RemoveNoFollow(context.Context, *RemoveNoFollowRequest) (*FilePath, error) {
	return nil, status.Errorf(codes.Unimplemented, "method RemoveNoFollow not implemented")
}
func (UnimplementedFilesServer) Rename(context.Context, *RenameFileRequest) (*FileInfo, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Rename not implemented")
}
func (UnimplementedFilesServer) Fenced(context.Context, *FencedRequest) (*FencedReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Fenced not implemented")
}
func (UnimplementedFilesServer) Roots(context.Context, *RootsRequest) (*RootsReply, error) {
	return nil, status.Errorf(codes.Unimplemented, "method Roots not implemented")
}
func (UnimplementedFilesServer) ReadMany(*ReadManyRequest, grpc.ServerStreamingServer[ManyFile]) error {
	return status.Errorf(codes.Unimplemented, "method ReadMany not implemented")
}
func (UnimplementedFilesServer) Watch(*WatchRequest, grpc.ServerStreamingServer[WatchBatch]) error {
	return status.Errorf(codes.Unimplemented, "method Watch not implemented")
}
func (UnimplementedFilesServer) mustEmbedUnimplementedFilesServer() {}
func (UnimplementedFilesServer) testEmbeddedByValue()               {}

type UnsafeFilesServer interface {
	mustEmbedUnimplementedFilesServer()
}

func RegisterFilesServer(s grpc.ServiceRegistrar, srv FilesServer) {
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Files_ServiceDesc, srv)
}

func _Files_Read_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(FilePath)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Read(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Read_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Read(ctx, req.(*FilePath))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Write_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(WriteFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Write(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Write_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Write(ctx, req.(*WriteFileRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_WriteCompressed_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(WriteFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).WriteCompressed(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_WriteCompressed_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).WriteCompressed(ctx, req.(*WriteFileRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Stat_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(StatRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Stat(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Stat_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Stat(ctx, req.(*StatRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_List_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(FilePath)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).List(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_List_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).List(ctx, req.(*FilePath))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_MakeDir_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(FilePath)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).MakeDir(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_MakeDir_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).MakeDir(ctx, req.(*FilePath))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Remove_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(RemoveFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Remove(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Remove_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Remove(ctx, req.(*RemoveFileRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_RemoveNoFollow_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(RemoveNoFollowRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).RemoveNoFollow(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_RemoveNoFollow_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).RemoveNoFollow(ctx, req.(*RemoveNoFollowRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Rename_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(RenameFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Rename(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Rename_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Rename(ctx, req.(*RenameFileRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Fenced_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(FencedRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Fenced(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Fenced_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Fenced(ctx, req.(*FencedRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_Roots_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(RootsRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(FilesServer).Roots(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Files_Roots_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(FilesServer).Roots(ctx, req.(*RootsRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Files_ReadMany_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ReadManyRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(FilesServer).ReadMany(m, &grpc.GenericServerStream[ReadManyRequest, ManyFile]{ServerStream: stream})
}

type Files_ReadManyServer = grpc.ServerStreamingServer[ManyFile]

func _Files_Watch_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(WatchRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(FilesServer).Watch(m, &grpc.GenericServerStream[WatchRequest, WatchBatch]{ServerStream: stream})
}

type Files_WatchServer = grpc.ServerStreamingServer[WatchBatch]

var Files_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "bento.remenv.v1.Files",
	HandlerType: (*FilesServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Read",
			Handler:    _Files_Read_Handler,
		},
		{
			MethodName: "Write",
			Handler:    _Files_Write_Handler,
		},
		{
			MethodName: "WriteCompressed",
			Handler:    _Files_WriteCompressed_Handler,
		},
		{
			MethodName: "Stat",
			Handler:    _Files_Stat_Handler,
		},
		{
			MethodName: "List",
			Handler:    _Files_List_Handler,
		},
		{
			MethodName: "MakeDir",
			Handler:    _Files_MakeDir_Handler,
		},
		{
			MethodName: "Remove",
			Handler:    _Files_Remove_Handler,
		},
		{
			MethodName: "RemoveNoFollow",
			Handler:    _Files_RemoveNoFollow_Handler,
		},
		{
			MethodName: "Rename",
			Handler:    _Files_Rename_Handler,
		},
		{
			MethodName: "Fenced",
			Handler:    _Files_Fenced_Handler,
		},
		{
			MethodName: "Roots",
			Handler:    _Files_Roots_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "ReadMany",
			Handler:       _Files_ReadMany_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "Watch",
			Handler:       _Files_Watch_Handler,
			ServerStreams: true,
		},
	},
	Metadata: "bento/remenv/v1/files.proto",
}
