.PHONY: build test vet doctor qualify verify verify-unit verify-integration verify-security verify-infrastructure verify-release
build:
	bash scripts/build.sh
test:
	go test -race ./...
	PYTHONPATH=sdk/python python3 -m unittest discover -s tests -v
vet:
	go vet ./...
doctor:
	go run ./cmd/cli doctor
qualify:
	python3 scripts/qualification.py $(QUALIFY_ARGS)
qualify-boot:
	python3 scripts/firecracker_proof.py --output .artifacts/firecracker-proof.json $(PROOF_ARGS)
verify:
	python3 scripts/verify.py all
verify-unit:
	python3 scripts/verify.py unit
verify-integration:
	python3 scripts/verify.py integration
verify-security:
	python3 scripts/verify.py security
verify-infrastructure:
	python3 scripts/verify.py infrastructure
verify-release:
	python3 scripts/verify.py release
