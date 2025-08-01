.PHONY: help build run test clean docker lint fmt vet deps dev

# 默认目标
help:
	@echo "Available targets:"
	@echo "  build    - Build the application"
	@echo "  run      - Run the application"
	@echo "  test     - Run tests"
	@echo "  clean    - Clean build artifacts"
	@echo "  docker   - Build Docker image"
	@echo "  lint     - Run golangci-lint"
	@echo "  fmt      - Format code"
	@echo "  vet      - Run go vet"
	@echo "  deps     - Download dependencies"
	@echo "  dev      - Run in development mode"

# 构建应用
build:
	@echo "Building application..."
	go build -o bin/server ./cmd/server
	go build -o bin/worker ./cmd/worker

# 运行应用
run: build
	@echo "Running application..."
	./bin/server

# 开发模式运行
dev:
	@echo "Running in development mode..."
	go run ./cmd/server

# 运行测试
test:
	@echo "Running tests..."
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# 清理构建产物
clean:
	@echo "Cleaning..."
	rm -rf bin/
	rm -f coverage.out coverage.html

# 构建Docker镜像
docker:
	@echo "Building Docker image..."
	docker build -t gmail-forwarder-backend:latest .

# 代码检查
lint:
	@echo "Running golangci-lint..."
	golangci-lint run

# 格式化代码
fmt:
	@echo "Formatting code..."
	go fmt ./...

# 静态分析
vet:
	@echo "Running go vet..."
	go vet ./...

# 下载依赖
deps:
	@echo "Downloading dependencies..."
	go mod download
	go mod tidy

# 生成Swagger文档
swag:
	@echo "Generating Swagger docs..."
	swag init -g ./cmd/server/main.go -o ./docs

# 数据库迁移
migrate-up:
	@echo "Running database migrations..."
	go run ./cmd/migrate up

migrate-down:
	@echo "Rolling back database migrations..."
	go run ./cmd/migrate down

# 运行所有检查
check: fmt vet lint test
	@echo "All checks passed!"