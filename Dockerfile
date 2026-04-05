FROM golang:1.22 AS builder

ARG SERVICE_NAME
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/service ./cmd/${SERVICE_NAME}

FROM gcr.io/distroless/base-debian12

COPY --from=builder /out/service /service
ENTRYPOINT ["/service"]

