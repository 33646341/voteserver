package grpcserver

import (
	"context"
	"testing"

	votepb "github.com/33646341/voteserver/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestServer_RejectsEmptyUser(t *testing.T) {
	s, _ := newTestStore(t)
	srv := NewVoteServer(s)
	_, err := srv.Vote(context.Background(), &votepb.VoteRequest{Topic: "go"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestServer_RejectsUnknownTopic(t *testing.T) {
	s, _ := newTestStore(t)
	srv := NewVoteServer(s)
	_, err := srv.Vote(context.Background(), &votepb.VoteRequest{UserId: "u", Topic: "rust"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestServer_GetResultsReturnsAllTopics(t *testing.T) {
	s, _ := newTestStore(t)
	srv := NewVoteServer(s)
	_, _ = srv.Vote(context.Background(), &votepb.VoteRequest{UserId: "alice", Topic: "go"})
	res, err := srv.GetResults(context.Background(), &votepb.Empty{})
	if err != nil { t.Fatal(err) }
	if res.Counts["go"] != 1 { t.Fatalf("go count=%d", res.Counts["go"]) }
	for _, topic := range []string{"k8s", "ebpf"} {
		if _, ok := res.Counts[topic]; !ok {
			t.Errorf("topic %s missing from results", topic)
		}
	}
}

func TestServer_VoteUnvoteSuccess(t *testing.T) {
	s, _ := newTestStore(t)
	srv := NewVoteServer(s)
	ctx := context.Background()

	rep, err := srv.Vote(ctx, &votepb.VoteRequest{UserId: "u1", Topic: "go"})
	if err != nil || !rep.Applied {
		t.Fatalf("vote: %v applied=%v", err, rep.GetApplied())
	}
	rep, err = srv.Vote(ctx, &votepb.VoteRequest{UserId: "u1", Topic: "go"})
	if err != nil || rep.Applied {
		t.Fatalf("vote idempotent: %v applied=%v", err, rep.GetApplied())
	}

	rep, err = srv.Unvote(ctx, &votepb.VoteRequest{UserId: "u1", Topic: "go"})
	if err != nil || !rep.Applied {
		t.Fatalf("unvote: %v applied=%v", err, rep.GetApplied())
	}
}

func TestServer_UnvoteValidation(t *testing.T) {
	s, _ := newTestStore(t)
	srv := NewVoteServer(s)
	if _, err := srv.Unvote(context.Background(), &votepb.VoteRequest{Topic: "go"}); err == nil {
		t.Fatal("want error for empty user")
	}
	if _, err := srv.Unvote(context.Background(), &votepb.VoteRequest{UserId: "u", Topic: "nope"}); err == nil {
		t.Fatal("want error for bad topic")
	}
}

func TestShortMethod(t *testing.T) {
	if got := shortMethod("/vote.v1.VoteService/Vote"); got != "Vote" {
		t.Fatalf("got %q", got)
	}
	if got := shortMethod("Plain"); got != "Plain" {
		t.Fatalf("got %q", got)
	}
}

func TestUnaryServerInterceptor(t *testing.T) {
	ic := UnaryServerInterceptor()
	called := false
	resp, err := ic(context.Background(), "req",
		&grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(ctx context.Context, req any) (any, error) {
			called = true
			return "ok", nil
		})
	if !called || err != nil || resp != "ok" {
		t.Fatalf("interceptor failed: %v %v", resp, err)
	}
}
