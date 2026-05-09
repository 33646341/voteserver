package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	votepb "github.com/33646341/voteserver/proto"
)

type Handler struct {
	client votepb.VoteServiceClient
	rpcTimeout time.Duration
}

func NewHandler(c votepb.VoteServiceClient, t time.Duration) *Handler {
	return &Handler{client: c, rpcTimeout: t}
}

type voteBody struct {
	Topic string `json:"topic"`
}

type voteResp struct {
	OK      bool `json:"ok"`
	Applied bool `json:"applied"`
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (h *Handler) extract(r *http.Request) (userID, topic string, code int, err string) {
	userID = r.Header.Get("X-User-ID")
	if userID == "" {
		return "", "", http.StatusBadRequest, "X-User-ID header required"
	}
	var b voteBody
	if e := json.NewDecoder(r.Body).Decode(&b); e != nil || b.Topic == "" {
		return "", "", http.StatusBadRequest, "request body must be {\"topic\":\"...\"}"
	}
	return userID, b.Topic, 0, ""
}

func (h *Handler) Vote(w http.ResponseWriter, r *http.Request) {
	userID, topic, code, msg := h.extract(r)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.rpcTimeout)
	defer cancel()
	rep, err := h.client.Vote(ctx, &votepb.VoteRequest{UserId: userID, Topic: topic})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voteResp{OK: true, Applied: rep.GetApplied()})
}

func (h *Handler) Unvote(w http.ResponseWriter, r *http.Request) {
	userID, topic, code, msg := h.extract(r)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.rpcTimeout)
	defer cancel()
	rep, err := h.client.Unvote(ctx, &votepb.VoteRequest{UserId: userID, Topic: topic})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voteResp{OK: true, Applied: rep.GetApplied()})
}

func (h *Handler) Results(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.rpcTimeout)
	defer cancel()
	rep, err := h.client.GetResults(ctx, &votepb.Empty{})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep.GetCounts())
}
