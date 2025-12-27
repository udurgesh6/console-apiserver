.PHONY: all go-server ts-client clean

OPENAPI_FILE=openapi.yaml
GEN_IMAGE=openapitools/openapi-generator-cli
GENERATED_SERVER=generated-openapi/server
BINARY_NAME=console-apiserver
IMAGE_NAME=$(BINARY_NAME)
IMAGE_TAG?= latest
BUILD_DIR=build
# Directory where the compiled binary will be placed
BIN_DIR=$(BUILD_DIR)/bin
# GO_FLAGS= -trimpath -ldflags "-s -w"
GO_FLAGS=
ARTIFACT_REGISTRY=asia-south1-docker.pkg.dev/mimetic-surf-479011-v0/phishsheriff

all: clean go-server compile postman docker

compile:
	# Ensure the build directory exists and compile the Go server
	mkdir -p $(BIN_DIR)
	# Copy openapi.yaml to handlers directory for embedding
	@if [ -f "../../common/openapi/openapi.yaml" ]; then \
		cp ../../common/openapi/openapi.yaml handlers/openapi.yaml; \
	elif [ -f "../../../common/openapi/openapi.yaml" ]; then \
		cp ../../../common/openapi/openapi.yaml handlers/openapi.yaml; \
	else \
		echo "Warning: Could not find common/openapi/openapi.yaml to copy"; \
	fi
	go mod tidy
	GOOS=linux CGO_ENABLED=0 go build $(GO_FLAGS) -o $(BIN_DIR)/$(BINARY_NAME) .
	@echo "Binary compiled: $(BIN_DIR)/$(BINARY_NAME)"
	# Clean up copied file
	@rm -f handlers/openapi.yaml

docker-build: compile
	mkdir -p $(BUILD_DIR)
	@docker buildx create --name phishsheriff-builderx --use --bootstrap 2>/dev/null || docker buildx use phishsheriff-builderx 2>/dev/null || true
	docker buildx build --platform linux/amd64,linux/arm64 -t $(IMAGE_NAME):$(IMAGE_TAG) --load -f Dockerfile .
	@echo "Docker image built: $(IMAGE_NAME):$(IMAGE_TAG)"

console-apiserver-up: docker-build
	# Ensure the Docker image is built before running
	@echo "Running Docker container..."
	docker run --rm --network phishsheriff-network -p 8080:8080 $(IMAGE_NAME):$(IMAGE_TAG)
	@echo "Server running at http://localhost:8080"

console-apiserver-run: docker-build publish
	# Ensure the Docker image is built before running
	@echo "Running Docker container..."
	docker run --rm --network phishsheriff-network --name $(BINARY_NAME) -p 8080:8080 $(ARTIFACT_REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG)
	@echo "Server running at http://localhost:8080"

publish: compile
	@echo "Building and publishing Docker image (multi-platform)..."
	mkdir -p $(BUILD_DIR)
	@docker buildx create --name phishsheriff-builderx --use --bootstrap 2>/dev/null || docker buildx use phishsheriff-builderx 2>/dev/null || true
	gcloud auth configure-docker asia-south1-docker.pkg.dev
	docker buildx build --platform linux/amd64,linux/arm64 -t $(ARTIFACT_REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG) --push -f Dockerfile .
	@echo "Docker image published: $(ARTIFACT_REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG)"

clean:
	rm -rf $(GENERATED_SERVER)
	rm -rf $(BUILD_DIR)
