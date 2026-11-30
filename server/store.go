package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	serversPerPage = 50
	serversTTL     = 60 * time.Second
	metricsTTL     = 60 * time.Second
)

type App struct {
	db            *pgxpool.Pool
	cache         *queryCache
	limits        *rateLimiter
	geo           *geoIP
	adminPassword string
}

type Server struct {
	ID               string  `json:"id" proto:"1"`
	Address          string  `json:"address" proto:"2"`
	Country          string  `json:"country" proto:"3"`
	Latitute         float64 `json:"latitute" proto:"4"`
	Longitude        float64 `json:"longitude" proto:"5"`
	Status           int32   `json:"status" proto:"6"`
	LastUpdated      *string `json:"lastUpdated" proto:"7"`
	LastStatusUpdate *string `json:"lastStatusUpdate" proto:"8"`
}

type ServerData struct {
	ServerID     string `json:"serverId" proto:"1"`
	Hostname     string `json:"hostname" proto:"2"`
	Map          string `json:"map" proto:"3"`
	MaxPlayers   int32  `json:"maxPlayers" proto:"4"`
	PlayersCount int32  `json:"playersCount" proto:"5"`
	BotsCount    int32  `json:"botsCount" proto:"6"`
	Version      string `json:"version" proto:"7"`
	Secure       bool   `json:"secure" proto:"8"`
	Tags         string `json:"tags" proto:"9"`
}

type ServerRow struct {
	ServerData ServerData `json:"ServerData" proto:"1"`
	Server     Server     `json:"Server" proto:"2"`
}

type PlayersDataRaw struct {
	ServerID       string          `json:"serverId"`
	List           json.RawMessage `json:"list"`
	MaxLast24Hours json.RawMessage `json:"maxLast24Hours"`
	MaxLast7Days   json.RawMessage `json:"maxLast7Days"`
	MaxLast30Days  json.RawMessage `json:"maxLast30Days"`
	Timestamp      string          `json:"timestamp"`
}

type ServerDetailRaw struct {
	Server      Server          `json:"Server"`
	ServerData  *ServerData     `json:"ServerData"`
	PlayersData *PlayersDataRaw `json:"PlayersData"`
}

type MetricsRow struct {
	ID                   int32           `json:"id"`
	CheckedLast24Hours   json.RawMessage `json:"checkedLast24Hours"`
	CheckedLast7Days     json.RawMessage `json:"checkedLast7Days"`
	CheckedLast30Days    json.RawMessage `json:"checkedLast30Days"`
	PrefilterLast24Hours json.RawMessage `json:"prefilterLast24Hours"`
	PrefilterLast7Days   json.RawMessage `json:"prefilterLast7Days"`
	PrefilterLast30Days  json.RawMessage `json:"prefilterLast30Days"`
	PlayersLast24Hours   json.RawMessage `json:"playersLast24Hours"`
	PlayersLast7Days     json.RawMessage `json:"playersLast7Days"`
	PlayersLast30Days    json.RawMessage `json:"playersLast30Days"`
}

const serverCols = `s."ID", s."Address", s."Country", s."Latitute", s."Longitude", s."Status", s."LastUpdated"::text, s."LastStatusUpdate"::text`

func scanServer(s *Server) []any {
	return []any{&s.ID, &s.Address, &s.Country, &s.Latitute, &s.Longitude, &s.Status, &s.LastUpdated, &s.LastStatusUpdate}
}

func (a *App) allServers(ctx context.Context) ([]ServerRow, error) {
	return cached(ctx, a.cache, "servers:all", serversTTL, func(ctx context.Context) ([]ServerRow, error) {
		rows, err := a.db.Query(ctx, `SELECT sd."ServerID", sd."Hostname", sd."Map", sd."MaxPlayers", sd."PlayersCount", sd."BotsCount", sd."Version", sd."Secure", sd."Tags", `+serverCols+`
			FROM "ServerData" sd JOIN "Server" s ON s."ID" = sd."ServerID"
			WHERE s."Status" = 0 AND s."LastUpdated" IS NOT NULL`)
		if err != nil {
			return nil, err
		}
		out := []ServerRow{}
		for rows.Next() {
			var r ServerRow
			d := &r.ServerData
			dest := append([]any{&d.ServerID, &d.Hostname, &d.Map, &d.MaxPlayers, &d.PlayersCount, &d.BotsCount, &d.Version, &d.Secure, &d.Tags}, scanServer(&r.Server)...)
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	})
}

func (a *App) serversByID(ctx context.Context, ids []string) ([]ServerRow, error) {
	all, err := a.allServers(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := []ServerRow{}
	for _, s := range all {
		if want[s.ServerData.ServerID] {
			out = append(out, s)
		}
	}
	return out, nil
}

func (a *App) serverDetail(ctx context.Context, id string) (*ServerDetailRaw, error) {
	return cached(ctx, a.cache, "servers:"+id, serversTTL, func(ctx context.Context) (*ServerDetailRaw, error) {
		var r ServerDetailRaw
		var d struct {
			ServerID, Hostname, Map, Version, Tags *string
			MaxPlayers, PlayersCount, BotsCount    *int32
			Secure                                 *bool
		}
		var p struct {
			ServerID, Timestamp *string
			List, H24, H7, H30  []byte
		}
		dest := append(scanServer(&r.Server), &d.ServerID, &d.Hostname, &d.Map, &d.MaxPlayers, &d.PlayersCount, &d.BotsCount, &d.Version, &d.Secure, &d.Tags,
			&p.ServerID, &p.List, &p.H24, &p.H7, &p.H30, &p.Timestamp)
		err := a.db.QueryRow(ctx, `SELECT `+serverCols+`,
				sd."ServerID", sd."Hostname", sd."Map", sd."MaxPlayers", sd."PlayersCount", sd."BotsCount", sd."Version", sd."Secure", sd."Tags",
				pd."ServerID", pd."List", pd."MaxLast24Hours", pd."MaxLast7Days", pd."MaxLast30Days", pd."Timestamp"::text
			FROM "Server" s
			LEFT JOIN "ServerData" sd ON s."ID" = sd."ServerID"
			LEFT JOIN "PlayersData" pd ON s."ID" = pd."ServerID"
			WHERE s."ID" = $1 AND s."Status" = 0 AND s."LastUpdated" IS NOT NULL
			LIMIT 1`, id).Scan(dest...)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if d.ServerID != nil {
			r.ServerData = &ServerData{*d.ServerID, *d.Hostname, *d.Map, *d.MaxPlayers, *d.PlayersCount, *d.BotsCount, *d.Version, *d.Secure, *d.Tags}
		}
		if p.ServerID != nil {
			r.PlayersData = &PlayersDataRaw{*p.ServerID, p.List, p.H24, p.H7, p.H30, *p.Timestamp}
		}
		return &r, nil
	})
}

func (a *App) metricsRow(ctx context.Context) (*MetricsRow, error) {
	return cached(ctx, a.cache, "metrics:all", metricsTTL, func(ctx context.Context) (*MetricsRow, error) {
		var m MetricsRow
		err := a.db.QueryRow(ctx, `SELECT "ID", "CheckedLast24Hours", "CheckedLast7Days", "CheckedLast30Days",
			"PrefilterLast24Hours", "PrefilterLast7Days", "PrefilterLast30Days",
			"PlayersLast24Hours", "PlayersLast7Days", "PlayersLast30Days" FROM "Metrics" LIMIT 1`).Scan(
			&m.ID, &m.CheckedLast24Hours, &m.CheckedLast7Days, &m.CheckedLast30Days,
			&m.PrefilterLast24Hours, &m.PrefilterLast7Days, &m.PrefilterLast30Days,
			&m.PlayersLast24Hours, &m.PlayersLast7Days, &m.PlayersLast30Days)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return &m, err
	})
}

func (a *App) filteredServersCount(ctx context.Context) (int64, error) {
	return cached(ctx, a.cache, "metrics:filtered", metricsTTL, func(ctx context.Context) (int64, error) {
		var n int64
		err := a.db.QueryRow(ctx, `SELECT count(*) FROM "Server" WHERE "LastUpdated" IS NOT NULL AND "Status" >= 2 AND "Status" NOT IN (5, 9)`).Scan(&n)
		return n, err
	})
}

type queryCache struct {
	rdb           *redis.Client
	hash, pending string
}

func newQueryCache(rdb *redis.Client, prefix string) *queryCache {
	return &queryCache{rdb: rdb, hash: prefix + ":data", pending: prefix + ":pending:"}
}

type cacheEntry struct {
	Data      json.RawMessage `json:"data"`
	ExpiresAt int64           `json:"expiresAt"`
}

func (c *queryCache) get(ctx context.Context, key string) json.RawMessage {
	s, err := c.rdb.HGet(ctx, c.hash, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			slog.ErrorContext(ctx, "cache get", "key", key, "err", err)
		}
		return nil
	}
	var e cacheEntry
	if err := json.Unmarshal([]byte(s), &e); err != nil {
		return nil
	}
	if e.ExpiresAt <= time.Now().UnixMilli() {
		c.rdb.HDel(ctx, c.hash, key)
		return nil
	}
	if string(e.Data) == "null" {
		return nil
	}
	return e.Data
}

func cached[T any](ctx context.Context, c *queryCache, key string, ttl time.Duration, query func(context.Context) (T, error)) (T, error) {
	var v T
	if raw := c.get(ctx, key); raw != nil && json.Unmarshal(raw, &v) == nil {
		return v, nil
	}
	locked, err := c.rdb.SetNX(ctx, c.pending+key, "1", 30*time.Second).Result()
	if err != nil {
		slog.ErrorContext(ctx, "cache lock", "key", key, "err", err)
		locked = true
	}
	if !locked {
		for range 60 {
			select {
			case <-ctx.Done():
				return v, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			if raw := c.get(ctx, key); raw != nil && json.Unmarshal(raw, &v) == nil {
				return v, nil
			}
		}
	} else {
		defer c.rdb.Del(context.WithoutCancel(ctx), c.pending+key)
	}
	v, err = query(ctx)
	if err != nil {
		return v, err
	}
	data, err := json.Marshal(v)
	if err == nil {
		entry, _ := json.Marshal(cacheEntry{Data: data, ExpiresAt: time.Now().Add(ttl).UnixMilli()})
		if err := c.rdb.HSet(ctx, c.hash, key, entry).Err(); err != nil {
			slog.ErrorContext(ctx, "cache set", "key", key, "err", err)
		}
	}
	return v, nil
}

type ipKey struct{}

func clientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := r.Header.Get("cf-connecting-ip")
		if ip == "" {
			ip, _, _ = strings.Cut(r.Header.Get("x-forwarded-for"), ",")
		}
		if ip == "" {
			ip = r.Header.Get("x-real-ip")
		}
		if ip == "" {
			ip, _, _ = net.SplitHostPort(r.RemoteAddr)
		}
		if ip == "" || ip == "127.0.0.1" || ip == "::1" {
			ip = "0.0.0.0"
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ipKey{}, ip)))
	})
}

func ipFrom(ctx context.Context) string {
	ip, _ := ctx.Value(ipKey{}).(string)
	return ip
}
