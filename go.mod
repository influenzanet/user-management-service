module github.com/influenzanet/user-management-service

go 1.26.0

require (
	github.com/coneno/logger v1.2.2
	github.com/golang-jwt/jwt/v4 v4.5.2
	github.com/golang/mock v1.6.0
	github.com/golang/protobuf v1.5.4
	github.com/influenzanet/go-utils v0.2.14
	github.com/influenzanet/logging-service v0.2.1-staging.6
	github.com/influenzanet/messaging-service v1.8.0-staging.8
	go.mongodb.org/mongo-driver v1.17.9
	golang.org/x/crypto v0.58.0
	golang.org/x/term v0.47.0
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.11
)

require google.golang.org/genproto/googleapis/rpc v0.0.0-20260622175928-b703f567277d // indirect

require (
	github.com/golang/snappy v0.0.4 // indirect
	github.com/influenzanet/study-service v1.9.3-staging.2
	github.com/klauspost/compress v1.18.7 // indirect
	github.com/montanaflynn/stats v0.7.1 // indirect
	github.com/nyaruka/phonenumbers v1.4.4
	github.com/xdg-go/pbkdf2 v1.0.0 // indirect
	github.com/xdg-go/scram v1.1.2 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

godebug default=go1.25
