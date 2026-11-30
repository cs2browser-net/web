package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/swiftly-headquarters/minato/server"
)

type rateLimiter struct {
	db   *pgxpool.Pool
	rdb  *redis.Client
	hash string
}

const rateLimitCacheTTL = 5 * time.Second

type rateLimitEntry struct {
	Count       int    `json:"count"`
	WindowStart string `json:"windowStart"`
	ExpiresAt   int64  `json:"expiresAt"`
}

func isoTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func (l *rateLimiter) cacheGet(ctx context.Context, field string) (int, time.Time, bool) {
	s, err := l.rdb.HGet(ctx, l.hash, field).Result()
	if err != nil {
		return 0, time.Time{}, false
	}
	var e rateLimitEntry
	if json.Unmarshal([]byte(s), &e) != nil {
		return 0, time.Time{}, false
	}
	start, err := time.Parse(time.RFC3339, e.WindowStart)
	if err != nil {
		return 0, time.Time{}, false
	}
	if e.ExpiresAt <= time.Now().UnixMilli() {
		l.rdb.HDel(ctx, l.hash, field)
		return 0, time.Time{}, false
	}
	return e.Count, start, true
}

func (l *rateLimiter) cacheSet(ctx context.Context, field string, count int, start time.Time) {
	b, _ := json.Marshal(rateLimitEntry{Count: count, WindowStart: isoTime(start), ExpiresAt: time.Now().Add(rateLimitCacheTTL).UnixMilli()})
	if err := l.rdb.HSet(ctx, l.hash, field, b).Err(); err != nil {
		slog.ErrorContext(ctx, "rate limit cache set", "err", err)
	}
}

func tooMany(start time.Time, window time.Duration) error {
	left := math.Ceil(time.Until(start.Add(window)).Seconds())
	return server.NewError(http.StatusTooManyRequests, fmt.Sprintf("Rate limit exceeded. Please try again in %d seconds.", int(left)))
}

func (l *rateLimiter) Check(ctx context.Context, ip, kind string, window time.Duration, max int) error {
	now := time.Now().Truncate(time.Millisecond)
	field := ip + ":" + kind

	if count, start, ok := l.cacheGet(ctx, field); ok {
		if count >= max {
			return tooMany(start, window)
		}
		l.cacheSet(ctx, field, count+1, start)
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			_, err := l.db.Exec(ctx, `UPDATE "RateLimit" SET "Count" = $1, "LastSeen" = $2 WHERE "IP" = $3 AND "Kind" = $4 AND "WindowStart" = $5`,
				count+1, now.UTC(), ip, kind, start.UTC())
			if err != nil {
				slog.Error("rate limit update", "err", err)
			}
		}()
		return nil
	}

	var id string
	var count int
	var start time.Time
	err := l.db.QueryRow(ctx, `SELECT "ID", "Count", "WindowStart" FROM "RateLimit"
		WHERE "IP" = $1 AND "Kind" = $2 AND "WindowStart" >= $3 ORDER BY "WindowStart" DESC LIMIT 1`,
		ip, kind, now.Add(-window).UTC()).Scan(&id, &count, &start)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := l.db.Exec(ctx, `INSERT INTO "RateLimit" ("ID", "IP", "Kind", "Count", "LastSeen", "WindowStart") VALUES ($1, $2, $3, 1, $4, $4)`,
			uuid.New().String(), ip, kind, now.UTC()); err != nil {
			return err
		}
		l.cacheSet(ctx, field, 1, now)
		return nil
	case err != nil:
		return err
	}
	if count >= max {
		l.cacheSet(ctx, field, count, start)
		return tooMany(start, window)
	}
	l.cacheSet(ctx, field, count+1, start)
	_, err = l.db.Exec(ctx, `UPDATE "RateLimit" SET "Count" = $1, "LastSeen" = $2 WHERE "ID" = $3`, count+1, now.UTC(), id)
	return err
}
