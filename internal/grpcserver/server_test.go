package grpcserver

import (
	"context"
	"testing"

	votepb "github.com/33646341/voteserver/proto"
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
