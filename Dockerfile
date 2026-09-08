FROM golang:1.27.1-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tiny-agent .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/tiny-agent /tiny-agent

ENV LISTEN_IP=0.0.0.0 \
    LISTEN_PORT=8888

EXPOSE 8888

USER nonroot:nonroot
ENTRYPOINT ["/tiny-agent"]
