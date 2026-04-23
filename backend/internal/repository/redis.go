package repository

import (
	"context"
	"github.com/redis/go-redis/v9"
)

type RedisStateRepository struct {
	rdb *redis.Client
}

func NewRedisStateRepository(rdb *redis.Client) *RedisStateRepository {
	return &RedisStateRepository{rdb: rdb}
}

func (r *RedisStateRepository) SetBit(ctx context.Context, key string, offset int64, value int) error {
	return r.rdb.SetBit(ctx, key, offset, value).Err()
}

func (r *RedisStateRepository) GetBit(ctx context.Context, key string, offset int64) (int, error) {
	val, err := r.rdb.GetBit(ctx, key, offset).Result()
	return int(val), err
}

func (r *RedisStateRepository) BitCount(ctx context.Context, key string) (int64, error) {
	return r.rdb.BitCount(ctx, key, nil).Result()
}

func (r *RedisStateRepository) GetCompletedChunks(ctx context.Context, key string, total int) ([]int, error) {
	completed := []int{}
	for i := 0; i < total; i++ {
		val, _ := r.rdb.GetBit(ctx, key, int64(i)).Result()
		if val == 1 {
			completed = append(completed, i)
		}
	}
	return completed, nil
}

func (r *RedisStateRepository) Enqueue(ctx context.Context, queue string, payload string) error {
	return r.rdb.LPush(ctx, queue, payload).Err()
}
func (r *RedisStateRepository) Subscribe(ctx context.Context, channel string) (<-chan string, error) {
	pubsub := r.rdb.Subscribe(ctx, channel)
	ch := make(chan string)

	go func() {
		defer pubsub.Close()
		defer close(ch)
		for msg := range pubsub.Channel() {
			ch <- msg.Payload
		}
	}()

	return ch, nil
}

func (r *RedisStateRepository) Publish(ctx context.Context, channel string, message string) error {
	return r.rdb.Publish(ctx, channel, message).Err()
}
