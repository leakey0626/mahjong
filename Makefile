.PHONY: build run vet fmt test race check

build:
	go build -buildvcs=false -o bin/mahjong .

run:
	go run -buildvcs=false . -addr :8080

vet:
	go vet -buildvcs=false ./...

fmt:
	gofmt -w main.go mod src

test:
	go test ./... -count=1

race:
	go test ./... -race -count=1

check: fmt vet build test
