package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Yer01/weather-app/internal/models"
	"github.com/redis/go-redis/v9"
)

// operationTimeout bounds every cache call, retries included, so that an
// unreachable Redis delays a request instead of blocking it.
const operationTimeout = time.Second

// ErrMiss is returned by Get when the key is not in the cache.
var ErrMiss = errors.New("cache miss")

type Cache interface {
	Set(context.Context, string, models.WeatherData, time.Duration) error
	Get(context.Context, string) (models.WeatherData, error)
	Ping(context.Context) error
}

type redisCache struct {
	cache *redis.Client
}

func NewCache(address string) Cache {
	rc := redis.NewClient(&redis.Options{
		Addr:                  address,
		DialTimeout:           operationTimeout,
		DialerRetries:         1, // commands are retried anyway, fail fast when Redis is down
		ContextTimeoutEnabled: true,
	})

	return &redisCache{
		cache: rc,
	}
}

func (r *redisCache) Set(ctx context.Context, key string, data models.WeatherData, expirationTime time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	cachedata, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encoding cache data: %w", err)
	}

	if err := r.cache.Set(ctx, key, cachedata, expirationTime).Err(); err != nil {
		return fmt.Errorf("writing to cache: %w", err)
	}

	return nil
}

func (r *redisCache) Get(ctx context.Context, key string) (models.WeatherData, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	data, err := r.cache.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		log.Print("Cache Miss!")
		return models.WeatherData{}, ErrMiss
	}
	if err != nil {
		return models.WeatherData{}, fmt.Errorf("reading from cache: %w", err)
	}

	var weatherdata models.WeatherData

	if err = json.Unmarshal(data, &weatherdata); err != nil {
		return models.WeatherData{}, fmt.Errorf("decoding cached data: %w", err)
	}

	log.Print("Cache Hit!!!")
	return weatherdata, nil
}

func (r *redisCache) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	return r.cache.Ping(ctx).Err()
}
