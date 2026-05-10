package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	votepb "github.com/33646341/voteserver/proto"
	"google.golang.org/grpc"
)

type fakeClient struct {
	voteReply    *votepb.VoteReply
	voteErr      error
	unvoteReply  *votepb.VoteReply
	unvoteErr    error
	resultsReply *votepb.ResultsReply
	resultsErr   error
}

func (f *fakeClient) Vote(ctx context.Context, in *votepb.VoteRequest, opts ...grpc.CallOption) (*votepb.VoteReply, error) {
	return f.voteReply, f.voteErr
}
func (f *fakeClient) Unvote(ctx context.Context, in *votepb.VoteRequest, opts ...grpc.CallOption) (*votepb.VoteReply, error) {
	return f.unvoteReply, f.unvoteErr
}
func (f *fakeClient) GetResults(ctx context.Context, in *votepb.Empty, opts ...grpc.CallOption) (*votepb.ResultsReply, error) {
	return f.resultsReply, f.resultsErr
}

func doReq(h http.HandlerFunc, method, body, userID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/", bytes.NewBufferString(body))
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestVote_Success(t *testing.T) {
	fc := &fakeClient{voteReply: &votepb.VoteReply{Applied: true}}
	h := NewHandler(fc, time.Second)
	rec := doReq(h.Vote, "POST", `{"topic":"a"}`, "u1")
	if rec.Code != 200 {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var r voteResp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || !r.OK || !r.Applied {
		t.Fatalf("bad resp: %s", rec.Body.String())
	}
}

func TestVote_MissingUser(t *testing.T) {
	h := NewHandler(&fakeClient{}, time.Second)
	rec := doReq(h.Vote, "POST", `{"topic":"a"}`, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestVote_BadBody(t *testing.T) {
	h := NewHandler(&fakeClient{}, time.Second)
	rec := doReq(h.Vote, "POST", `{}`, "u1")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec.Code)
	}
	rec = doReq(h.Vote, "POST", `not-json`, "u1")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestVote_RPCError(t *testing.T) {
	fc := &fakeClient{voteErr: errors.New("boom")}
	h := NewHandler(fc, time.Second)
	rec := doReq(h.Vote, "POST", `{"topic":"a"}`, "u1")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestUnvote_Success(t *testing.T) {
	fc := &fakeClient{unvoteReply: &votepb.VoteReply{Applied: true}}
	h := NewHandler(fc, time.Second)
	rec := doReq(h.Unvote, "POST", `{"topic":"a"}`, "u1")
	if rec.Code != 200 {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestUnvote_MissingUser(t *testing.T) {
	h := NewHandler(&fakeClient{}, time.Second)
	rec := doReq(h.Unvote, "POST", `{"topic":"a"}`, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestUnvote_RPCError(t *testing.T) {
	fc := &fakeClient{unvoteErr: errors.New("boom")}
	h := NewHandler(fc, time.Second)
	rec := doReq(h.Unvote, "POST", `{"topic":"a"}`, "u1")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestResults_Success(t *testing.T) {
	fc := &fakeClient{resultsReply: &votepb.ResultsReply{Counts: map[string]int64{"a": 3}}}
	h := NewHandler(fc, time.Second)
	req := httptest.NewRequest("GET", "/results", nil)
	rec := httptest.NewRecorder()
	h.Results(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code=%d", rec.Code)
	}
	var counts map[string]int64
	if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil || counts["a"] != 3 {
		t.Fatalf("bad: %s", rec.Body.String())
	}
}

func TestResults_RPCError(t *testing.T) {
	fc := &fakeClient{resultsErr: errors.New("boom")}
	h := NewHandler(fc, time.Second)
	req := httptest.NewRequest("GET", "/results", nil)
	rec := httptest.NewRecorder()
	h.Results(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestMetricsMiddleware(t *testing.T) {
	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(201)
		_, _ = w.Write([]byte("ok"))
	})
	mw := MetricsMiddleware("/x", inner)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if !called || rec.Code != 201 {
		t.Fatalf("middleware failed code=%d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	inner2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	MetricsMiddleware("/y", inner2).ServeHTTP(rec2, httptest.NewRequest("GET", "/y", nil))
	if rec2.Code != 200 {
		t.Fatalf("default code=%d", rec2.Code)
	}
}
