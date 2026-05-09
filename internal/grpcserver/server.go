package grpcserver

import (
	"context"

	votepb "github.com/33646341/voteserver/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type VoteServer struct {
	votepb.UnimplementedVoteServiceServer
	store *Store
}

func NewVoteServer(s *Store) *VoteServer { return &VoteServer{store: s} }

func validate(req *votepb.VoteRequest) error {
	if req.GetUserId() == "" {
		return status.Error(codes.InvalidArgument, "user_id is required")
	}
	if !isAllowedTopic(req.GetTopic()) {
		return status.Errorf(codes.InvalidArgument, "topic %q not allowed", req.GetTopic())
	}
	return nil
}

func (v *VoteServer) Vote(ctx context.Context, req *votepb.VoteRequest) (*votepb.VoteReply, error) {
	if err := validate(req); err != nil {
		return nil, err
	}
	applied, err := v.store.Vote(ctx, req.UserId, req.Topic)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &votepb.VoteReply{Applied: applied}, nil
}

func (v *VoteServer) Unvote(ctx context.Context, req *votepb.VoteRequest) (*votepb.VoteReply, error) {
	if err := validate(req); err != nil {
		return nil, err
	}
	applied, err := v.store.Unvote(ctx, req.UserId, req.Topic)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &votepb.VoteReply{Applied: applied}, nil
}

func (v *VoteServer) GetResults(ctx context.Context, _ *votepb.Empty) (*votepb.ResultsReply, error) {
	counts, err := v.store.Counts(ctx, AllowedTopics)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &votepb.ResultsReply{Counts: counts}, nil
}
