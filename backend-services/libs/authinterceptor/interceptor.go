package authinterceptor

import (
	"context"
	"os"
	"reflect"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

type contextKey string

const (
	orgIDKey  contextKey = "org_id"
	userIDKey contextKey = "user_id"
	roleKey   contextKey = "role"
)

// Context Helper Utilities
func ContextWithOrgContext(ctx context.Context, orgCtx *pb.OrgContext) context.Context {
	ctx = context.WithValue(ctx, orgIDKey, orgCtx.OrgId)
	ctx = context.WithValue(ctx, userIDKey, orgCtx.UserId)
	return context.WithValue(ctx, roleKey, orgCtx.Role)
}

func OrgIDFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(orgIDKey).(string)
	return val, ok
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(userIDKey).(string)
	return val, ok
}

func RoleFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(roleKey).(string)
	return val, ok
}

// AuthInterceptor verifies JWTs and extracts tenant contexts.
type AuthInterceptor struct {
	authClient    pb.AuthServiceClient
	bypassMethods map[string]bool
}

// NewAuthInterceptor builds the interceptor with a list of open bypass methods.
func NewAuthInterceptor(client pb.AuthServiceClient, bypassMethods []string) *AuthInterceptor {
	bypassMap := make(map[string]bool)
	for _, m := range bypassMethods {
		bypassMap[strings.ToLower(m)] = true
	}
	return &AuthInterceptor{
		authClient:    client,
		bypassMethods: bypassMap,
	}
}

// UnaryServerInterceptor handles single gRPC message verification checks.
func (a *AuthInterceptor) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		if a.shouldBypass(info.FullMethod) {
			return handler(ctx, req)
		}

		orgCtx, err := a.validateTokenFromMetadata(ctx)
		if err != nil {
			return nil, err
		}

		InjectOrgContext(req, orgCtx)

		return handler(ContextWithOrgContext(ctx, orgCtx), req)
	}
}

// StreamServerInterceptor handles streaming gRPC verification checks.
func (a *AuthInterceptor) StreamServerInterceptor() grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		if a.shouldBypass(info.FullMethod) {
			return handler(srv, ss)
		}

		orgCtx, err := a.validateTokenFromMetadata(ss.Context())
		if err != nil {
			return err
		}

		// Wrap server stream context to inject tenant data context
		wrappedStream := &wrappedServerStream{
			ServerStream: ss,
			ctx:          ContextWithOrgContext(ss.Context(), orgCtx),
		}

		return handler(srv, wrappedStream)
	}
}

func (a *AuthInterceptor) shouldBypass(method string) bool {
	return a.bypassMethods[strings.ToLower(method)]
}

func (a *AuthInterceptor) validateTokenFromMetadata(ctx context.Context) (*pb.OrgContext, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing request metadata")
	}

	serviceToken := os.Getenv("SERVICE_TOKEN")
	if serviceToken != "" {
		tokens := md.Get("x-service-token")
		if len(tokens) > 0 && tokens[0] == serviceToken {
			return &pb.OrgContext{
				OrgId: "",
				Role:  "service",
			}, nil
		}
	}

	authHeaders := md.Get("authorization")
	if len(authHeaders) == 0 {
		return nil, status.Error(codes.Unauthenticated, "authorization token is required")
	}

	tokenParts := strings.Split(authHeaders[0], " ")
	if len(tokenParts) != 2 || strings.ToLower(tokenParts[0]) != "bearer" {
		return nil, status.Error(codes.Unauthenticated, "authorization header format must be Bearer <token>")
	}

	resp, err := a.authClient.ValidateToken(ctx, &pb.ValidateTokenRequest{Token: tokenParts[1]})
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "token validation failed: %v", err)
	}

	if !resp.Valid || resp.Context == nil {
		return nil, status.Error(codes.Unauthenticated, "invalid token credentials")
	}

	return resp.Context, nil
}

type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedServerStream) Context() context.Context {
	return w.ctx
}

// InjectOrgContext uses reflection to set the Context field of a request struct if it is empty.
func InjectOrgContext(req interface{}, orgCtx *pb.OrgContext) {
	val := reflect.ValueOf(req)
	if val.Kind() != reflect.Ptr || val.IsNil() {
		return
	}
	elem := val.Elem()
	if elem.Kind() != reflect.Struct {
		return
	}
	field := elem.FieldByName("Context")
	if field.IsValid() && field.CanSet() && field.Type() == reflect.TypeOf((*pb.OrgContext)(nil)) {
		if field.IsNil() {
			field.Set(reflect.ValueOf(orgCtx))
		} else {
			existing, ok := field.Interface().(*pb.OrgContext)
			if ok && (existing == nil || existing.OrgId == "") {
				field.Set(reflect.ValueOf(orgCtx))
			}
		}
	}
}

// ForwardMetadata extracts authorization credentials from incoming metadata and attaches them as outgoing metadata.
func ForwardMetadata(ctx context.Context) context.Context {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx
	}
	auths := md.Get("authorization")
	if len(auths) == 0 {
		return ctx
	}
	return metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", auths[0]))
}

