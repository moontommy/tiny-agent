package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

func main() {
	http.HandleFunc("/hello", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]string{"message": "Hello, World!"})
	})

	http.HandleFunc("/health", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, map[string]string{"status": "ok"})
	})

	http.HandleFunc("/info", func(writer http.ResponseWriter, request *http.Request) {
		cpuUsage, err := cpu.Percent(time.Second, false)
		if err != nil {
			http.Error(writer, "could not read CPU usage", http.StatusInternalServerError)
			return
		}

		memory, err := mem.VirtualMemory()
		if err != nil {
			http.Error(writer, "could not read memory usage", http.StatusInternalServerError)
			return
		}

		storage, err := disk.Usage("/")
		if err != nil {
			http.Error(writer, "could not read storage usage", http.StatusInternalServerError)
			return
		}

		writeJSON(writer, map[string]any{
			"os":           runtime.GOOS,
			"architecture": runtime.GOARCH,
			"go_version":   runtime.Version(),
			"cpu": map[string]any{
				"cores":     runtime.NumCPU(),
				"usage_pct": math.Round(cpuUsage[0]*100) / 100,
			},
			"memory": map[string]any{
				"total_mb":     math.Round(float64(memory.Total)/1024/1024*100) / 100,
				"used_mb":      math.Round(float64(memory.Used)/1024/1024*100) / 100,
				"free_mb":      math.Round(float64(memory.Free)/1024/1024*100) / 100,
				"available_mb": math.Round(float64(memory.Available)/1024/1024*100) / 100,
				"usage_pct":    math.Round(memory.UsedPercent*100) / 100,
			},
			"storage": map[string]any{
				"path":      "/",
				"total_gb":  math.Round(float64(storage.Total)/1024/1024/1024*100) / 100,
				"used_gb":   math.Round(float64(storage.Used)/1024/1024/1024*100) / 100,
				"free_gb":   math.Round(float64(storage.Free)/1024/1024/1024*100) / 100,
				"usage_pct": math.Round(storage.UsedPercent*100) / 100,
			},
		})
	})

	logger := log.New(os.Stdout, "", log.LstdFlags)
	listen_port := os.Getenv("LISTEN_PORT")
	listen_ip := os.Getenv("LISTEN_IP")
	if listen_port == "" {
		listen_port = "8888"
	}
	portNumber, err := strconv.Atoi(listen_port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		logger.Fatalf("invalid LISTEN_PORT value %q: must be a number between 1 and 65535", listen_port)
	}

	if listen_ip == "" {
		listen_ip = "localhost"
	}
	listen_address := listen_ip + ":" + listen_port
	logger.Printf("starting API address=%s os=%s architecture=%s go_version=%s", listen_address, runtime.GOOS, runtime.GOARCH, runtime.Version())
	log.Fatal(http.ListenAndServe(listen_address, loggingMiddleware(http.DefaultServeMux, logger)))
}

func loggingMiddleware(next http.Handler, logger *log.Logger) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		logger.Printf("incoming request from %s method=%s path=%s", request.RemoteAddr, request.Method, request.URL.Path)

		next.ServeHTTP(writer, request)

		logger.Printf("request completed from %s method=%s path=%s duration=%s", request.RemoteAddr, request.Method, request.URL.Path, time.Since(startedAt))
	})
}

func writeJSON(writer http.ResponseWriter, value any) {
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(value)
}
