package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpsv "github.com/33646341/voteserver/internal/httpserver"
	votepb "github.com/33646341/voteserver/proto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", envOr("HTTP_ADDR", ":8080"), "HTTP listen address")
	grpcTarget := flag.String("grpc-target", envOr("GRPC_TARGET", "127.0.0.1:50051"),
		"gRPC target. In K8s use 'dns:///grpcserver-headless.default.svc.cluster.local:50051' for client-side LB.")
	webDir := flag.String("web-dir", envOr("WEB_DIR", "./web"), "static frontend directory")
	flag.Parse()

	// 负载均衡
	conn, err := grpc.NewClient(*grpcTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingConfig":[{"round_robin":{}}]}`),
	)
	if err != nil {
		log.Fatalf("grpc dial %s: %v", *grpcTarget, err)
	}
	defer conn.Close()

	h := httpsv.NewHandler(votepb.NewVoteServiceClient(conn), 3*time.Second)

	mux := http.NewServeMux()
	mux.Handle("/api/vote", httpsv.MetricsMiddleware("/api/vote", methodPost(h.Vote)))
	mux.Handle("/api/unvote", httpsv.MetricsMiddleware("/api/unvote", methodPost(h.Unvote)))
	mux.Handle("/api/results", httpsv.MetricsMiddleware("/api/results", methodGet(h.Results)))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	srv := &http.Server{Addr: *addr, Handler: logMW(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("httpserver listening on %s, grpc=%s, web=%s", *addr, *grpcTarget, *webDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("shutting down")
	srv.Close()
}

func methodPost(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

func methodGet(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(t))
	})
}
