package remenvapi

//go:generate sh -c "protoc -I proto --go_out=remenvv1 --go_opt=module=github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1 --go-grpc_out=remenvv1 --go-grpc_opt=module=github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1 proto/bento/remenv/v1/*.proto"
