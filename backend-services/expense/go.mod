module github.com/mydungeon/self-accounting-microservices/backend-services/expense

go 1.25.1

require (
	github.com/lib/pq v1.12.3
	github.com/google/uuid v1.6.0
	github.com/mydungeon/self-accounting-microservices v0.0.0
	github.com/mydungeon/self-accounting-microservices/backend-services/libs v0.0.0
	google.golang.org/protobuf v1.36.11
	google.golang.org/grpc v1.82.0
)

replace (
	github.com/mydungeon/self-accounting-microservices => ../../
	github.com/mydungeon/self-accounting-microservices/backend-services/libs => ../libs
)
