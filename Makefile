.PHONY: build test demo docker

build:
	go build -o alertdiet .

test:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test ./...

demo:
	go run . demo

docker:
	docker build -t alertdiet .
