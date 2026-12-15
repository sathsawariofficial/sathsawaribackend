package redis

import (
	"fmt"
	"time"

	"github.com/go-redis/redis"
)

func SetRedisValueTTL(rdb *redis.Client, key string, value string, ttl time.Duration) (err error) {
	err = rdb.Set(key, value, ttl).Err()
	return
}

func SetRedisValue(rdb *redis.Client, key string, value string) (err error) {
	err = rdb.Set(key, value, 0).Err()
	return
}

func DeleteRedisValue(rdb *redis.Client, key string) (err error) {
	err = rdb.Del(key).Err()
	return
}

func GetRedisValue(rdb *redis.Client, key string) (value string, err error) {
	value, err = rdb.Get(key).Result()
	if err == redis.Nil {
		err = fmt.Errorf("key does not exist")
		return
	} else if err != nil {
		return
	}
	return
}

// SetIfAbsent writes a key only when nothing holds it, and says whether it did.
func SetIfAbsent(rdb *redis.Client, key, value string, ttl time.Duration) (bool, error) {
	return rdb.SetNX(key, value, ttl).Result()
}

// ExtendTTL gives a key that exists a new life, and does nothing to one that does not.
func ExtendTTL(rdb *redis.Client, key string, ttl time.Duration) error {
	return rdb.Expire(key, ttl).Err()
}

// IncrementWithTTL adds one to a counter and starts its expiry the first time it is
// touched, so the count covers a fixed window from the first hit rather than sliding
// forever. It returns the new count.
func IncrementWithTTL(rdb *redis.Client, key string, ttl time.Duration) (count int64, err error) {
	count, err = rdb.Incr(key).Result()
	if err != nil {
		return
	}

	if count == 1 {
		err = rdb.Expire(key, ttl).Err()
	}

	return
}

// Decrement takes one off a counter, giving back something IncrementWithTTL counted
// that turned out not to count. The expiry is left as it was.
func Decrement(rdb *redis.Client, key string) (err error) {
	return rdb.Decr(key).Err()
}

// GetCounter reads a counter, treating a missing one as zero.
func GetCounter(rdb *redis.Client, key string) (count int64, err error) {
	count, err = rdb.Get(key).Int64()
	if err == redis.Nil {
		return 0, nil
	}

	return
}

// KeyExists says whether a key is still alive.
func KeyExists(rdb *redis.Client, key string) (bool, error) {
	n, err := rdb.Exists(key).Result()
	return n > 0, err
}
