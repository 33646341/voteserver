package grpcserver

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/redis/go-redis/v9"
)

//go:embed lua/vote.lua
var voteLuaSrc string

//go:embed lua/unvote.lua
var unvoteLuaSrc string

// Store 封装了 Redis，并挂了两个原子 Lua 脚本。
// 目标是保证“不重复投票”和“不丢票”。
type Store struct {
	rdb        *redis.Client
	voteScript *redis.Script
	unvoteScr  *redis.Script
}

func NewStore(rdb *redis.Client) *Store {
	return &Store{
		rdb:        rdb,
		voteScript: redis.NewScript(voteLuaSrc),
		unvoteScr:  redis.NewScript(unvoteLuaSrc),
	}
}

func userKey(userID string) string  { return "vote:user:" + userID }
func countKey(topic string) string  { return "vote:count:" + topic }

// 用户之前没给这个 topic 投过票，才会返回 true
func (s *Store) Vote(ctx context.Context, userID, topic string) (bool, error) {
	res, err := s.voteScript.Run(ctx, s.rdb,
		[]string{userKey(userID), countKey(topic)}, topic).Int64()
	if err != nil {
		RedisErrors.WithLabelValues("vote").Inc()
		return false, fmt.Errorf("vote script: %w", err)
	}
	return res == 1, nil
}

// 只有在真的撤销了一张已投票时才返回 true
func (s *Store) Unvote(ctx context.Context, userID, topic string) (bool, error) {
	res, err := s.unvoteScr.Run(ctx, s.rdb,
		[]string{userKey(userID), countKey(topic)}, topic).Int64()
	if err != nil {
		RedisErrors.WithLabelValues("unvote").Inc()
		return false, fmt.Errorf("unvote script: %w", err)
	}
	return res == 1, nil
}

// 返回所有允许 topic 的当前票数
func (s *Store) Counts(ctx context.Context, topics []string) (map[string]int64, error) {
	if len(topics) == 0 {
		return map[string]int64{}, nil
	}
	keys := make([]string, len(topics))
	for i, t := range topics {
		keys[i] = countKey(t)
	}
	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		RedisErrors.WithLabelValues("mget").Inc()
		return nil, fmt.Errorf("mget counts: %w", err)
	}
	out := make(map[string]int64, len(topics))
	for i, v := range vals {
		switch x := v.(type) {
		case nil:
			out[topics[i]] = 0
		case string:
			var n int64
			fmt.Sscanf(x, "%d", &n)
			out[topics[i]] = n
		}
	}
	return out, nil
}
