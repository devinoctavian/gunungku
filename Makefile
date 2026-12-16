.PHONY: run vet test build build-linux loadtest deploy-wizard clean

run:
	go run ./cmd/server

vet:
	go vet ./...

test:
	go test -p 1 -count=1 -v ./...

build:
	go build -o bin/gunungku ./cmd/server
	go build -o bin/loadtest ./cmd/loadtest

build-linux:
	GOOS=linux GOARCH=amd64 go build -o bin/gunungku-linux ./cmd/server
	GOOS=linux GOARCH=amd64 go build -o bin/loadtest-linux ./cmd/loadtest

loadtest:
	go run ./cmd/loadtest -url http://127.0.0.1:8080 -trail gunung-putri -n 50 -members 2

deploy-wizard:
	bash scripts/aws-deploy-wizard.sh

clean:
	rm -rf bin
