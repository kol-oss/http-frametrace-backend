package redisstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Store struct{ RDB *redis.Client }

func New(redisURL string) (*Store, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	rdb := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &Store{RDB: rdb}, nil
}
func (s *Store) Close() error { return s.RDB.Close() }

const queueKey = "hft:runs:queue"

func userActiveKey(userID string) string { return "hft:user:" + userID + ":active_run" }
func runLockKey(runID string) string     { return "hft:run:" + runID + ":lock" }
func idemKey(userID, key string) string  { return "hft:idem:" + userID + ":" + key }

func (s *Store) Enqueue(ctx context.Context, runID string, _ time.Time) error {
	return s.RDB.RPush(ctx, queueKey, runID).Err()
}
func (s *Store) Remove(ctx context.Context, runID string) error {
	return s.RDB.LRem(ctx, queueKey, 0, runID).Err()
}
func (s *Store) ClaimNext(ctx context.Context) (string, bool, error) {
	v, err := s.RDB.LPop(ctx, queueKey).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}
func (s *Store) QueueLength(ctx context.Context) (int64, error) {
	return s.RDB.LLen(ctx, queueKey).Result()
}

func (s *Store) SetUserActiveRun(ctx context.Context, userID, runID string, ttl time.Duration) (bool, error) {
	return s.RDB.SetNX(ctx, userActiveKey(userID), runID, ttl).Result()
}
func (s *Store) ClearUserActiveRun(ctx context.Context, userID, runID string) error {
	// only clear if value matches
	script := redis.NewScript(`if redis.call('get', KEYS[1]) == ARGV[1] then return redis.call('del', KEYS[1]) else return 0 end`)
	return script.Run(ctx, s.RDB, []string{userActiveKey(userID)}, runID).Err()
}
func (s *Store) GetUserActiveRun(ctx context.Context, userID string) (string, error) {
	v, err := s.RDB.Get(ctx, userActiveKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return v, err
}
func (s *Store) SetIdempotency(ctx context.Context, userID, key, runID string, ttl time.Duration) error {
	return s.RDB.Set(ctx, idemKey(userID, key), runID, ttl).Err()
}
func (s *Store) GetIdempotency(ctx context.Context, userID, key string) (string, bool, error) {
	v, err := s.RDB.Get(ctx, idemKey(userID, key)).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}
func (s *Store) AcquireRunLock(ctx context.Context, runID string, ttl time.Duration) (bool, error) {
	return s.RDB.SetNX(ctx, runLockKey(runID), "1", ttl).Result()
}
func (s *Store) ReleaseRunLock(ctx context.Context, runID string) error {
	return s.RDB.Del(ctx, runLockKey(runID)).Err()
}
