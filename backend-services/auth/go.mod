module github.com/mydungeon/self-accounting-microservices/backend-services/auth

go 1.25.1

require (
	github.com/golang-jwt/jwt/v5 v5.2.1
	github.com/lib/pq v1.12.3
	github.com/mydungeon/self-accounting-microservices v0.0.0
	golang.org/x/crypto v0.50.0
	google.golang.org/grpc v1.82.0
)

require (
	golang.org/x/net v0.53.0 // indirect
	golang.org/x/sys v0.43.0 // indirect
	golang.org/x/text v0.36.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260414002931-afd174a4e478 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
)

replace (
	github.com/mydungeon/self-accounting-microservices => ../../
	github.com/mydungeon/self-accounting-microservices/backend-services/libs => ../libs
)
