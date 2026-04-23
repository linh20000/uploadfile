package repository

import (
	"context"
	"github.com/redis/go-redis/v9"
)

type RedisBroker struct {
	rdb *redis.Client
}

func NewRedisBroker(rdb *redis.Client) *RedisBroker {
	return &RedisBroker{rdb: rdb}
}

func (r *RedisBroker) Listen(ctx context.Context, queue string) (<-chan string, error) {
	ch := make(chan string)
	go func() {
		defer close(ch)
		for {
			// BLPOP blocks until an item is available in the list
			result, err := r.rdb.BLPop(ctx, 0, queue).Result()
			if err != nil {
				if err == context.Canceled {
					return
				}
				continue
			}
			if len(result) > 1 {
				ch <- result[1] // result[0] is the key name, result[1] is the value
			}
		}
	}()
	
	return ch, nil
}
func (r *RedisBroker) Publish(ctx context.Context, channel string, message string) error {
	return r.rdb.Publish(ctx, channel, message).Err()
}
