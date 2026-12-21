FROM golang:1.27.1-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o nodemail-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o seed ./cmd/seed
RUN CGO_ENABLED=0 GOOS=linux go build -o check-login ./cmd/checklogin

FROM alpine:3.23
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/nodemail-server .
COPY --from=builder /app/seed .
COPY --from=builder /app/check-login .
COPY --from=builder /app/db ./db
RUN mkdir -p /app/storage
EXPOSE 8080
CMD ["./nodemail-server"]
