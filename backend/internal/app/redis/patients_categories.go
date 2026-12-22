package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"patients_categories/internal/app/config"

	"github.com/go-redis/redis/v8"
)

// servicePrefix — префикс сервиса, чтобы ключи в общем Redis
// не пересекались с ключами других приложений.
const servicePrefix = "patients_categories."

const jwtPrefix = "jwt."

type Client struct {
	client *redis.Client
}

func New(ctx context.Context, cfg config.RedisConfig) (*Client, error) {
	redisClient := redis.NewClient(&redis.Options{
		Addr:        cfg.Host + ":" + strconv.Itoa(cfg.Port),
		Username:    cfg.User,
		Password:    cfg.Password,
		DB:          0,
		DialTimeout: cfg.DialTimeout,
		ReadTimeout: cfg.ReadTimeout,
	})

	if _, err := redisClient.Ping(ctx).Result(); err != nil {
		return nil, fmt.Errorf("cant ping redis: %w", err)
	}

	return &Client{client: redisClient}, nil
}

func (c *Client) Close() error {
	return c.client.Close()
}

func getJWTKey(token string) string {
	return servicePrefix + jwtPrefix + token
}

// WriteJWTToBlacklist сохраняет разлогиненный токен до момента истечения его срока.
func (c *Client) WriteJWTToBlacklist(ctx context.Context, jwtStr string, jwtTTL time.Duration) error {
	if jwtTTL <= 0 {
		return nil
	}
	return c.client.Set(ctx, getJWTKey(jwtStr), true, jwtTTL).Err()
}

// IsJWTBlacklisted сообщает, лежит ли токен в чёрном списке.
func (c *Client) IsJWTBlacklisted(ctx context.Context, jwtStr string) (bool, error) {
	err := c.client.Get(ctx, getJWTKey(jwtStr)).Err()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// =========================================================
// Лента сессии: случайный набор id карточек + текущая позиция.
// Ключи: patients_categories.feed.<owner>.ids (LIST) и .pos (STRING).
// owner = user.<id> для авторизованного, guest.<session> для гостя.
// =========================================================

const (
	feedPrefix     = "feed."
	feedListSuffix = ".ids"
	feedPosSuffix  = ".pos"

	// FeedSize — размер набора карточек в ленте сессии.
	FeedSize = 100

	feedTTL = 24 * time.Hour
)

func feedKey(owner, suffix string) string {
	return servicePrefix + feedPrefix + owner + suffix
}

// ReplaceFeed сохраняет новый набор id и сбрасывает позицию на 0.
func (c *Client) ReplaceFeed(ctx context.Context, owner string, ids []uint) error {
	idsKey := feedKey(owner, feedListSuffix)
	posKey := feedKey(owner, feedPosSuffix)

	values := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		values = append(values, id)
	}

	pipe := c.client.TxPipeline()
	pipe.Del(ctx, idsKey)
	if len(values) > 0 {
		pipe.RPush(ctx, idsKey, values...)
	}
	pipe.Expire(ctx, idsKey, feedTTL)
	pipe.Set(ctx, posKey, 0, feedTTL)
	_, err := pipe.Exec(ctx)
	return err
}

// FeedLen возвращает количество карточек в текущем наборе ленты.
func (c *Client) FeedLen(ctx context.Context, owner string) (int64, error) {
	return c.client.LLen(ctx, feedKey(owner, feedListSuffix)).Result()
}

// FeedIDAt возвращает id карточки по порядковому номеру в наборе (с 0).
func (c *Client) FeedIDAt(ctx context.Context, owner string, index int64) (uint, error) {
	val, err := c.client.LIndex(ctx, feedKey(owner, feedListSuffix), index).Uint64()
	return uint(val), err
}

// FeedPosition возвращает текущую позицию просмотра в наборе (с 0).
func (c *Client) FeedPosition(ctx context.Context, owner string) (int64, error) {
	pos, err := c.client.Get(ctx, feedKey(owner, feedPosSuffix)).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	return pos, err
}

// SetFeedPosition сохраняет текущую позицию и продлевает срок жизни набора.
func (c *Client) SetFeedPosition(ctx context.Context, owner string, pos int64) error {
	pipe := c.client.TxPipeline()
	pipe.Set(ctx, feedKey(owner, feedPosSuffix), pos, feedTTL)
	pipe.Expire(ctx, feedKey(owner, feedListSuffix), feedTTL)
	_, err := pipe.Exec(ctx)
	return err
}

// FeedIndexOf возвращает индекс карточки в текущем наборе или -1.
func (c *Client) FeedIndexOf(ctx context.Context, owner string, id uint) (int64, error) {
	idx, err := c.client.LPos(ctx, feedKey(owner, feedListSuffix), strconv.FormatUint(uint64(id), 10), redis.LPosArgs{}).Result()
	if errors.Is(err, redis.Nil) {
		return -1, nil
	}
	return idx, err
}
