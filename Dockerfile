FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN go build -o toy-blockchain .

FROM alpine:3.19
WORKDIR /data
COPY --from=builder /app/toy-blockchain /usr/local/bin/toy-blockchain
EXPOSE 8001
ENTRYPOINT ["toy-blockchain"]
