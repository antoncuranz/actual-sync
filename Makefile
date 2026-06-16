APP_IMAGE ?= actual-sync:local

.PHONY: build test format image

build:
	go build ./...

test:
	go test ./...

format:
	gofmt -w $$(find cmd config internal pkg -name '*.go')

image:
	docker build -t $(APP_IMAGE) .
