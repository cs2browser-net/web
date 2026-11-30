package main

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"github.com/swiftly-headquarters/minato/middleware"
	"github.com/swiftly-headquarters/minato/server"
	"github.com/swiftly-headquarters/minato/web"
)

//go:embed all:dist
var dist embed.FS

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatal(".env: ", err)
	}

	addr := flag.String("addr", ":"+cmp.Or(os.Getenv("PORT"), "8080"), "listen address")
	dev := flag.Bool("dev", false, "proxy the web app to the Vite dev server on http://localhost:5173")
	proto := flag.String("proto", "", "write the gRPC contract (.proto) to this file and exit")
	flag.Parse()

	if *proto != "" {
		api := newAPI(&App{})
		if err := os.WriteFile(*proto, []byte(api.ProtoFile()), 0o644); err != nil {
			log.Fatal(err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	redisOpts, err := redis.ParseURL(os.Getenv("CACHE_URL"))
	if err != nil {
		log.Fatal("CACHE_URL: ", err)
	}
	rdb := redis.NewClient(redisOpts)

	app := &App{
		db:            db,
		cache:         newQueryCache(rdb, os.Getenv("QUERY_CACHE_KEY")),
		limits:        &rateLimiter{db: db, rdb: rdb, hash: os.Getenv("RATELIMITS_CACHE_KEY")},
		geo:           newGeoIPFromEnv(),
		adminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	api := newAPI(app)
	server.Handle(api, "GET /healthz", web.Live())
	registerCrawlerFiles(api)
	server.Handle(api, "/", webApp(app, *dev))
	api.OnStop = func(context.Context) { db.Close(); rdb.Close() }

	log.Printf("listening on %s", *addr)
	if err := api.Run(ctx, *addr); err != nil {
		log.Fatal(err)
	}
}

func newAPI(app *App) *server.API {
	api := server.New("cs2browser", "1.0.0")
	api.GRPCService = "cs2browser.v1.App"
	api.Use(middleware.RequestID(middleware.RequestIDConfig{}), middleware.Logger(nil), clientIP)
	registerPublic(api, app)
	registerSite(api, app)
	registerAdmin(api, app)
	return api
}
