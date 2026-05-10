package grpcserver

import (
	"context"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewStore(rdb), mr
}

func TestVote_IdempotentForSameUserSameTopic(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	for i, want := range []bool{true, false, false} {
		got, err := s.Vote(ctx, "alice", "go")
		if err != nil { t.Fatalf("vote: %v", err) }
		if got != want { t.Fatalf("call %d: applied=%v want %v", i, got, want) }
	}
	cs, _ := s.Counts(ctx, []string{"go"})
	if cs["go"] != 1 {
		t.Fatalf("count=%d want 1 (idempotent)", cs["go"])
	}
}

func TestVote_DifferentTopicsByOneUser(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	for _, topic := range []string{"go", "k8s", "ebpf"} {
		applied, err := s.Vote(ctx, "alice", topic)
		if err != nil || !applied {
			t.Fatalf("vote %s: applied=%v err=%v", topic, applied, err)
		}
	}
	cs, _ := s.Counts(ctx, []string{"go", "k8s", "ebpf"})
	for _, c := range cs {
		if c != 1 {
			t.Fatalf("counts=%v expected each=1", cs)
		}
	}
}

func TestUnvote(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	if applied, _ := s.Unvote(ctx, "alice", "go"); applied {
		t.Fatal("unvote on never-voted should be no-op")
	}
	_, _ = s.Vote(ctx, "alice", "go")
	if applied, _ := s.Unvote(ctx, "alice", "go"); !applied {
		t.Fatal("unvote should report applied=true")
	}
	if applied, _ := s.Unvote(ctx, "alice", "go"); applied {
		t.Fatal("second unvote should be no-op")
	}
	cs, _ := s.Counts(ctx, []string{"go"})
	if cs["go"] != 0 {
		t.Fatalf("count=%d want 0", cs["go"])
	}
	if applied, _ := s.Vote(ctx, "alice", "go"); !applied {
		t.Fatal("vote again after unvote should apply")
	}
}

// 同一个用户开很多 goroutine，同时给同一个 topic 投票，最终计数是 1
func TestVote_ConcurrentSameUserSameTopic(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	const N = 200

	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			_, _ = s.Vote(ctx, "alice", "go")
		}()
	}
	wg.Wait()

	cs, _ := s.Counts(ctx, []string{"go"})
	if cs["go"] != 1 {
		t.Fatalf("count=%d want 1 (concurrent dedup failed)", cs["go"])
	}
}

// 很多不同用户并发投同一个 topic，计数等于用户数
func TestVote_ConcurrentManyUsersSameTopic(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	const N = 500

	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		i := i
		go func() {
			defer wg.Done()
			user := "u-" + itoa(i)
			_, _ = s.Vote(ctx, user, "go")
		}()
	}
	wg.Wait()

	cs, _ := s.Counts(ctx, []string{"go"})
	if cs["go"] != N {
		t.Fatalf("count=%d want %d", cs["go"], N)
	}
}

func TestStore_CountsEmpty(t *testing.T) {
	s, _ := newTestStore(t)
	out, err := s.Counts(context.Background(), nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("empty counts: %v %v", out, err)
	}
}

func itoa(n int) string {
	if n == 0 { return "0" }
	var b [20]byte
	i := len(b)
	for n > 0 { i--; b[i] = byte('0' + n%10); n /= 10 }
	return string(b[i:])
}
