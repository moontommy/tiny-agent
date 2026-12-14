# Tiny Agent

Tiny Agent is a small Go HTTP API that exposes health checks and host
runtime metrics.

## Endpoints

- `GET /hello` returns a greeting.
- `GET /health` returns a service health response.
- `GET /info` returns Go, OS, CPU, memory, and root filesystem usage data.

## Run locally

```sh
go run .
```

The server listens on `localhost:8888` by default. Configure the bind address
and port with `LISTEN_IP` and `LISTEN_PORT`:

```sh
LISTEN_IP=0.0.0.0 LISTEN_PORT=9000 go run .
```

Example request:

```sh
curl http://localhost:8888/info
```

## TUI monitor

Run the separate real-time monitor:

```sh
go run ./cmd/tiny-agent-monitor
```

By default it connects to `127.0.0.1:8888` and refreshes every 5 seconds.
Configure it with CLI parameters:

```sh
go run ./cmd/tiny-agent-monitor --ip 192.168.1.20 --port 8888 --refresh 3
```

Or copy `monitor.toml.example` to `monitor.toml` and edit it:

```toml
ip = "127.0.0.1"
port = 8888
refresh = 5
```

The monitor automatically reads `./monitor.toml`. Use `--config path/to/file.toml`
for another file. CLI values override TOML values. Press `q` or `Ctrl+C` to exit.

## Build

```sh
go build -o tiny-agent .
./tiny-agent
```

## Docker

```sh
docker build -t tiny-agent .
docker run --rm -p 8888:8888 tiny-agent
```

The image binds to `0.0.0.0:8888` and runs as a non-root user. A systemd unit
is provided in `tiny-agent.service` for host installations.
