module github.com/mydungeon/self-accounting-microservices/backend-services/auth

go 1.25.1

require (
	github.com/google/uuid v1.6.0
	github.com/lib/pq v1.12.3
	github.com/mydungeon/self-accounting-microservices v0.0.0
	github.com/golang-jwt/jwt/v5 v5.2.1
	golang.org/x/crypto v0.31.0
	google.golang.org/protobuf v1.36.11
	google.golang.org/grpc v1.82.0
)

replace (
	github.com/mydungeon/self-accounting-microservices => ../../
	github.com/mydungeon/self-accounting-microservices/backend-services/libs => ../libs
)
