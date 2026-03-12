FROM mcr.microsoft.com/devcontainers/go:2-1.25-trixie

# Install Go development tools
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && \
    go install github.com/google/wire/cmd/wire@latest && \
    go install github.com/air-verse/air@latest
