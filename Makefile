BINARY_NAME=synapse-bridge-mcp

all: build-ui build-go

build-ui:
	cd ui && npm install && npm run build

build-go:
	go build -o $(BINARY_NAME) ./cmd/synapse-bridge-mcp

clean:
	rm -f $(BINARY_NAME)
	rm -rf ui/dist

run: build-go
	./$(BINARY_NAME)

dev-ui:
	cd ui && npm run dev -- --host

.PHONY: all build-ui build-go clean run dev-ui
