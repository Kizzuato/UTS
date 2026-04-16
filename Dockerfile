# Stage 1: Build
FROM golang:1.21-alpine AS builder

# build-base no longer needed for pure Go MySQL driver
# but keeping ca-certificates for the build process if needed
RUN apk add --no-cache ca-certificates

WORKDIR /app

# Copy go.mod and go.sum
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary (CGO_ENABLED=0 for faster, statically linked pure Go binary)
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

# Stage 2: Run
FROM alpine:latest

# Install ca-certificates for AWS SDK communication
RUN apk add --no-cache ca-certificates

WORKDIR /root/

# Copy binary and static files from builder
COPY --from=builder /app/main .
COPY --from=builder /app/index.html .

# Expose port
EXPOSE 8080

# Command to run
CMD ["./main"]
