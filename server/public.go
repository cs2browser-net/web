package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/swiftly-headquarters/minato/server"
)

func tag(tags ...string) func(*server.Operation) {
	return func(o *server.Operation) { o.Tags = tags }
}

func registerPublic(api *server.API, app *App) {
	server.Get(api, "/api/servers", app.publicServers, tag("public"), func(o *server.Operation) {
		o.Summary = "List servers"
		o.Description = "Without `servers`: a page of 50 servers, filtered and sorted, as `{servers, count}`. With `servers`: just those servers, as a list."
		o.Responses = []server.Response{{Status: 200, Body: ServerPage{}, Description: "A page of servers"}}
	})
	server.Get(api, "/api/server", app.publicServer, tag("public"), func(o *server.Operation) {
		o.Summary = "Get one server with its players and player history (null when not listed)"
	})
	server.Get(api, "/api/filters", app.filters, tag("public"), func(o *server.Operation) {
		o.Summary = "List filter values with server counts"
		o.OperationID = "get-filters"
	})
	server.Get(api, "/api/location", app.publicLocation, tag("public"), func(o *server.Operation) {
		o.Summary = "Locate the caller by IP"
	})
	for _, size := range []string{"big", "small"} {
		server.Get(api, "/api/banners/{serverid}/"+size, func(ctx context.Context, in *BannerInput) (*BannerOutput, error) {
			return app.banner(ctx, in.ServerID, size)
		}, tag("public"), func(o *server.Operation) { o.Summary = "PNG banner (" + size + ") for a server" })

		server.Handle(api, "GET /banners/{serverid}/"+size+".png", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			out, err := app.banner(r.Context(), r.PathValue("serverid"), size)
			if err != nil {
				server.WriteError(w, err)
				return
			}
			w.Header().Set("Content-Type", out.ContentType)
			w.Header().Set("Content-Disposition", out.ContentDisposition)
			w.Header().Set("Cache-Control", out.CacheControl)
			w.Write(out.Body)
		}))
	}
}

type PublicServersInput struct {
	Servers          server.Optional[string] `query:"servers" doc:"Comma-separated server IDs. When set, only those servers are returned, as a list"`
	Page             server.Optional[string] `query:"page" doc:"Page number, 0-based. Left out, it is 1 (kept from the original API)"`
	Gamemode         server.Optional[string] `query:"gamemode" doc:"Gamemode slug, e.g. surf"`
	ServerName       server.Optional[string] `query:"server_name" doc:"Regex or text matched against hostname, tags and address"`
	ShowContinents   server.Optional[string] `query:"show_continents" doc:"Comma-separated continent codes to include"`
	HideContinents   server.Optional[string] `query:"hide_continents" doc:"Comma-separated continent codes to exclude"`
	ShowCountries    server.Optional[string] `query:"show_countries" doc:"Comma-separated country codes to include"`
	HideCountries    server.Optional[string] `query:"hide_countries" doc:"Comma-separated country codes to exclude"`
	ShowMaps         server.Optional[string] `query:"show_maps" doc:"Comma-separated maps to include"`
	HideMaps         server.Optional[string] `query:"hide_maps" doc:"Comma-separated maps to exclude"`
	ShowVersions     server.Optional[string] `query:"show_versions" doc:"Comma-separated game versions to include"`
	HideVersions     server.Optional[string] `query:"hide_versions" doc:"Comma-separated game versions to exclude"`
	ShowPings        server.Optional[string] `query:"show_pings" doc:"Comma-separated ping limits: keep servers at or below each"`
	HidePings        server.Optional[string] `query:"hide_pings" doc:"Comma-separated ping limits: drop servers at or below each"`
	HideEmptyServers server.Optional[string] `query:"hide_empty_servers" doc:"1 hides servers with no players"`
	ShowFullServers  server.Optional[string] `query:"show_full_servers" doc:"1 keeps full servers"`
	PlayersSort      server.Optional[string] `query:"players_sort" doc:"asc, desc or none"`
	PingSort         server.Optional[string] `query:"ping_sort" doc:"asc, desc or none"`
}

type AnyOutput struct {
	Body any
}

func splitParam(p server.Optional[string]) []string {
	if !p.Set {
		return nil
	}
	return strings.Split(p.Value, ",")
}

func jsNumber(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func pingParam(p server.Optional[string]) []float64 {
	var out []float64
	for _, s := range splitParam(p) {
		if f := jsNumber(s); !math.IsNaN(f) {
			out = append(out, f)
		}
	}
	return out
}

func sortParam(p server.Optional[string], name string) (string, error) {
	switch p.Value {
	case "", "asc", "desc", "none":
		return p.Value, nil
	}
	return "", server.Error422("validation failed", &server.ErrorDetail{Location: "query." + name, Message: "expected one of asc, desc, none", Value: p.Value})
}

func (a *App) publicServers(ctx context.Context, in *PublicServersInput) (*AnyOutput, error) {
	if in.Servers.Set {
		rows, err := a.serversByID(ctx, splitParam(in.Servers))
		return &AnyOutput{Body: rows}, err
	}
	q := ServerQuery{
		Page:             1,
		SearchBarQuery:   in.ServerName.Value,
		Gamemode:         in.Gamemode.Value,
		ShowFullServers:  in.ShowFullServers.Value == "1",
		HideEmptyServers: in.HideEmptyServers.Value == "1",
		ShowPings:        pingParam(in.ShowPings),
		HidePings:        pingParam(in.HidePings),
		ShowMaps:         splitParam(in.ShowMaps),
		HideMaps:         splitParam(in.HideMaps),
		ShowVersions:     splitParam(in.ShowVersions),
		HideVersions:     splitParam(in.HideVersions),
		ShowCountries:    splitParam(in.ShowCountries),
		HideCountries:    splitParam(in.HideCountries),
		ShowContinents:   splitParam(in.ShowContinents),
		HideContinents:   splitParam(in.HideContinents),
	}
	if in.Page.Value != "" {
		q.Page = jsNumber(in.Page.Value)
		if math.IsNaN(q.Page) {
			q.Page = 0
		}
		if q.Page < 0 || math.IsInf(q.Page, 0) {
			return nil, server.Error422("validation failed", &server.ErrorDetail{Location: "query.page", Message: "expected a number >= 0", Value: in.Page.Value})
		}
	}
	var err error
	if q.PingSort, err = sortParam(in.PingSort, "ping_sort"); err != nil {
		return nil, err
	}
	if q.PlayersSort, err = sortParam(in.PlayersSort, "players_sort"); err != nil {
		return nil, err
	}
	all, err := a.allServers(ctx)
	if err != nil {
		return nil, err
	}
	return &AnyOutput{Body: searchServers(all, q, a.geo.Locate(ctx, ipFrom(ctx)))}, nil
}

type PublicServerInput struct {
	ServerID string `query:"server_id" doc:"Server ID"`
	Mode     string `query:"mode" doc:"Histogram range: 1 = 24 hours (default), 2 = 7 days, 3 = 30 days"`
}

type PublicServerInfo struct {
	ServerID     string  `json:"server_id"`
	Hostname     string  `json:"hostname"`
	Address      string  `json:"address"`
	Map          string  `json:"map"`
	PlayersCount int32   `json:"players_count"`
	MaxPlayers   int32   `json:"max_players"`
	BotsCount    int32   `json:"bots_count"`
	Secure       bool    `json:"secure"`
	Version      string  `json:"version"`
	Tags         string  `json:"tags"`
	Country      string  `json:"country"`
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
}

type PublicServer struct {
	ServerInfo      PublicServerInfo `json:"server_info"`
	Players         json.RawMessage  `json:"players"`
	PlayerHistogram json.RawMessage  `json:"player_histogram"`
}

type PublicServerOutput struct {
	Body *PublicServer
}

func (a *App) publicServer(ctx context.Context, in *PublicServerInput) (*PublicServerOutput, error) {
	s, err := a.serverDetail(ctx, in.ServerID)
	if err != nil || s == nil {
		return &PublicServerOutput{}, err
	}
	out := &PublicServer{ServerInfo: PublicServerInfo{
		ServerID: s.Server.ID, Address: s.Server.Address, Country: s.Server.Country, Lat: s.Server.Latitute, Lon: s.Server.Longitude,
	}}
	if d := s.ServerData; d != nil {
		i := &out.ServerInfo
		i.Hostname, i.Map, i.PlayersCount, i.MaxPlayers, i.BotsCount = d.Hostname, d.Map, d.PlayersCount, d.MaxPlayers, d.BotsCount
		i.Secure, i.Version, i.Tags = d.Secure, d.Version, d.Tags
	}
	if p := s.PlayersData; p != nil {
		out.Players = p.List
		switch in.Mode {
		case "3":
			out.PlayerHistogram = p.MaxLast30Days
		case "2":
			out.PlayerHistogram = p.MaxLast7Days
		default:
			out.PlayerHistogram = p.MaxLast24Hours
		}
	}
	return &PublicServerOutput{Body: out}, nil
}

type FiltersOutput struct {
	Body Filters `proto:"1"`
}

func (a *App) filters(ctx context.Context, _ *struct{}) (*FiltersOutput, error) {
	all, err := a.allServers(ctx)
	if err != nil {
		return nil, err
	}
	return &FiltersOutput{Body: buildFilters(all)}, nil
}

type PublicLocationOutput struct {
	Body struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	}
}

func (a *App) publicLocation(ctx context.Context, _ *struct{}) (*PublicLocationOutput, error) {
	loc := a.geo.Locate(ctx, ipFrom(ctx))
	out := &PublicLocationOutput{}
	out.Body.Lat, out.Body.Lon = loc.Latitude, loc.Longitude
	return out, nil
}
