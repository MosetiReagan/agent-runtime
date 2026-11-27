.PHONY: build test vet doctor qualify
build:
	go build -trimpath -o bin/agent-runtime ./cmd/cli
test:
	go test -race ./...
	python3 -m unittest discover -s tests -v
vet:
	go vet ./...
doctor:
	go run ./cmd/cli doctor
qualify:
	python3 scripts/firecracker_proof.py --output .artifacts/firecracker-proof.json
