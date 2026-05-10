package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	grpcsv "github.com/33646341/voteserver/internal/grpcserver"
	httpsv "github.com/33646341/voteserver/internal/httpserver"
	votepb "github.com/33646341/voteserver/proto"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// 覆盖完整投票
type fullStack struct {
	mr   *miniredis.Miniredis
	grpc *grpc.Server
	http *httptest.Server
}

func (f *fullStack) Close() {
	f.http.Close()
	f.grpc.Stop()
	f.mr.Close()
}

func setupStack(t *testing.T) *fullStack {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil { t.Fatal(err) }

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := grpcsv.NewStore(rdb)

	lis := bufconn.Listen(1 << 20)
	gsrv := grpc.NewServer()
	votepb.RegisterVoteServiceServer(gsrv, grpcsv.NewVoteServer(store))
	go gsrv.Serve(lis)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil { t.Fatal(err) }

	h := httpsv.NewHandler(votepb.NewVoteServiceClient(conn), 3*time.Second)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/vote",   h.Vote)
	mux.HandleFunc("/api/unvote", h.Unvote)
	mux.HandleFunc("/api/results", h.Results)
	hsrv := httptest.NewServer(mux)

	return &fullStack{mr: mr, grpc: gsrv, http: hsrv}
}

func post(t *testing.T, url, user, topic string) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"topic": topic})
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("X-User-ID", user)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil { t.Fatal(err) }
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func TestE2E_NoDoubleVote_ConcurrentSameUser(t *testing.T) {
	s := setupStack(t); defer s.Close()
	const N = 200
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() { defer wg.Done(); post(t, s.http.URL+"/api/vote", "alice", "go") }()
	}
	wg.Wait()

	res, _ := http.Get(s.http.URL + "/api/results")
	defer res.Body.Close()
	var counts map[string]int64
	_ = json.NewDecoder(res.Body).Decode(&counts)
	if counts["go"] != 1 { t.Fatalf("count=%d want 1", counts["go"]) }
}

func TestE2E_NoLostVotes_ManyUsers(t *testing.T) {
	s := setupStack(t); defer s.Close()
	const N = 500
	var applied atomic.Int64
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		i := i
		go func() {
			defer wg.Done()
			user := fmt.Sprintf("u-%d", i)
			code, body := post(t, s.http.URL+"/api/vote", user, "k8s")
			if code == 200 && body["applied"] == true { applied.Add(1) }
		}()
	}
	wg.Wait()
	if applied.Load() != N { t.Fatalf("applied=%d want %d", applied.Load(), N) }

	res, _ := http.Get(s.http.URL + "/api/results")
	defer res.Body.Close()
	var counts map[string]int64
	_ = json.NewDecoder(res.Body).Decode(&counts)
	if counts["k8s"] != N { t.Fatalf("count=%d want %d", counts["k8s"], N) }
}
