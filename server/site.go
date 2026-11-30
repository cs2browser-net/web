package main

import (
	"context"
	"encoding/json"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/swiftly-headquarters/minato/server"
)

func op(id, summary string) func(*server.Operation) {
	return func(o *server.Operation) {
		o.OperationID, o.Summary, o.Tags = id, summary, []string{"site"}
	}
}

func registerSite(api *server.API, app *App) {
	server.Get(api, "/api/site/meta", app.getPageMeta, op("get-page-meta", "Title and description of a page"))
	server.Get(api, "/api/site/location", app.location, op("get-location", "Locate the caller by IP"))
	server.Post(api, "/api/site/servers/search", app.searchServers, op("search-servers", "Filtered, sorted page of servers"))
	server.Post(api, "/api/site/servers/by-ids", app.serversByIDs, op("get-servers-by-ids", "Servers with the given IDs"))
	server.Get(api, "/api/site/servers/{serverId}", app.server, op("get-server", "One server with players and history; no body when not listed"))
	server.Get(api, "/api/site/metrics", app.metrics, op("get-metrics", "Site-wide metrics"))
	server.Post(api, "/api/site/tasks/add-servers", app.addServers, op("add-servers", "Ask for servers to be listed"))
	server.Post(api, "/api/site/tasks/report-server", app.reportServer, op("report-server", "Report a server"))
}

type LocationOutput struct {
	Body Location `proto:"1"`
}

func (a *App) location(ctx context.Context, _ *struct{}) (*LocationOutput, error) {
	return &LocationOutput{Body: a.geo.Locate(ctx, ipFrom(ctx))}, nil
}

type SearchServersInput struct {
	Body ServerQuery `proto:"1"`
}

type ServerPageOutput struct {
	Body ServerPage `proto:"1"`
}

func (a *App) searchServers(ctx context.Context, in *SearchServersInput) (*ServerPageOutput, error) {
	all, err := a.allServers(ctx)
	if err != nil {
		return nil, err
	}
	return &ServerPageOutput{Body: searchServers(all, in.Body, a.geo.Locate(ctx, ipFrom(ctx)))}, nil
}

type ServersByIDsInput struct {
	Body struct {
		ServerIDs []string `json:"serverIds" maxItems:"1000" proto:"1"`
	} `proto:"1"`
}

type ServerListOutput struct {
	Body struct {
		Servers []ServerRow `json:"servers" proto:"1"`
	} `proto:"1"`
}

func (a *App) serversByIDs(ctx context.Context, in *ServersByIDsInput) (*ServerListOutput, error) {
	rows, err := a.serversByID(ctx, in.Body.ServerIDs)
	out := &ServerListOutput{}
	out.Body.Servers = rows
	return out, err
}

type Player struct {
	Name     string  `json:"Name" proto:"1"`
	Score    float64 `json:"Score" proto:"2"`
	Duration float64 `json:"Duration" proto:"3"`
}

type PlayersData struct {
	List           []Player           `json:"list" proto:"1"`
	MaxLast24Hours map[string]float64 `json:"maxLast24Hours" proto:"2"`
	MaxLast7Days   map[string]float64 `json:"maxLast7Days" proto:"3"`
	MaxLast30Days  map[string]float64 `json:"maxLast30Days" proto:"4"`
	Timestamp      string             `json:"timestamp" proto:"5"`
}

type ServerDetail struct {
	Server      Server       `json:"Server" proto:"1"`
	ServerData  *ServerData  `json:"ServerData,omitempty" proto:"2"`
	PlayersData *PlayersData `json:"PlayersData,omitempty" proto:"3"`
}

type ServerInput struct {
	ServerID string `path:"serverId" maxLength:"64" proto:"1"`
}

type ServerOutput struct {
	Body *ServerDetail `proto:"1"`
}

func (a *App) server(ctx context.Context, in *ServerInput) (*ServerOutput, error) {
	s, err := a.serverDetail(ctx, in.ServerID)
	if err != nil || s == nil {
		return &ServerOutput{}, err
	}
	out := &ServerDetail{Server: s.Server, ServerData: s.ServerData}
	if p := s.PlayersData; p != nil {
		out.PlayersData = &PlayersData{Timestamp: p.Timestamp}
		json.Unmarshal(p.List, &out.PlayersData.List)
		json.Unmarshal(p.MaxLast24Hours, &out.PlayersData.MaxLast24Hours)
		json.Unmarshal(p.MaxLast7Days, &out.PlayersData.MaxLast7Days)
		json.Unmarshal(p.MaxLast30Days, &out.PlayersData.MaxLast30Days)
	}
	return &ServerOutput{Body: out}, nil
}

type MetricsInput struct {
	Mode string `query:"mode" enum:"24h,7d,30d" required:"true" proto:"1"`
}

type MetricsOutput struct {
	Body struct {
		Players         map[string]float64 `json:"players" proto:"1"`
		Checked         map[string]float64 `json:"checked" proto:"2"`
		Prefiltered     map[string]float64 `json:"prefiltered" proto:"3"`
		FilteredServers int32              `json:"filteredServers" proto:"4"`
	} `proto:"1"`
}

func (a *App) metrics(ctx context.Context, in *MetricsInput) (*MetricsOutput, error) {
	m, err := a.metricsRow(ctx)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, server.Error404("metrics not found")
	}
	filtered, err := a.filteredServersCount(ctx)
	if err != nil {
		return nil, err
	}
	players, checked, prefiltered := m.PlayersLast24Hours, m.CheckedLast24Hours, m.PrefilterLast24Hours
	switch in.Mode {
	case "7d":
		players, checked, prefiltered = m.PlayersLast7Days, m.CheckedLast7Days, m.PrefilterLast7Days
	case "30d":
		players, checked, prefiltered = m.PlayersLast30Days, m.CheckedLast30Days, m.PrefilterLast30Days
	}
	out := &MetricsOutput{}
	out.Body.FilteredServers = int32(filtered)
	for _, f := range []struct {
		raw json.RawMessage
		dst *map[string]float64
	}{{players, &out.Body.Players}, {checked, &out.Body.Checked}, {prefiltered, &out.Body.Prefiltered}} {
		if err := json.Unmarshal(f.raw, f.dst); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type SuccessOutput struct {
	Body struct {
		Success bool `json:"success" proto:"1"`
	} `proto:"1"`
}

func success() *SuccessOutput {
	out := &SuccessOutput{}
	out.Body.Success = true
	return out
}

type AddServersInput struct {
	Body struct {
		ServerList []string `json:"serverList" minItems:"1" maxItems:"1000" proto:"1"`
	} `proto:"1"`
}

var blockedRanges = []struct {
	prefix netip.Prefix
	kind   string
}{
	{netip.MustParsePrefix("10.0.0.0/8"), "private"},
	{netip.MustParsePrefix("192.168.0.0/16"), "private"},
	{netip.MustParsePrefix("172.16.0.0/12"), "private"},
	{netip.MustParsePrefix("127.0.0.0/8"), "loopback"},
	{netip.MustParsePrefix("100.64.0.0/10"), "carrier-grade NAT"},
	{netip.MustParsePrefix("169.254.0.0/16"), "link-local"},
	{netip.MustParsePrefix("240.0.0.0/4"), "reserved"},
}

func checkServerAddress(s string) string {
	host, portStr, ok := strings.Cut(s, ":")
	if !ok {
		return "Invalid server format: " + s + ". Use format IP:PORT (e.g., 192.168.1.1:27015)"
	}
	portStr, _, _ = strings.Cut(portStr, ":")
	if port, err := strconv.Atoi(strings.TrimSpace(portStr)); err != nil || port < 1 || port > 65535 {
		return "Invalid port number in server: " + s + ". Port must be between 1 and 65535."
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		for _, r := range blockedRanges {
			if r.prefix.Contains(ip.Unmap()) {
				return "Server " + s + " is in the " + r.kind + " IP range and cannot be accessed."
			}
		}
	}
	return ""
}

func (a *App) addServers(ctx context.Context, in *AddServersInput) (*SuccessOutput, error) {
	for _, s := range in.Body.ServerList {
		if msg := checkServerAddress(s); msg != "" {
			return nil, server.Error400(msg)
		}
	}
	ip := ipFrom(ctx)
	if err := a.limits.Check(ctx, ip, "addServers", time.Minute, 1); err != nil {
		return nil, err
	}
	data, _ := json.Marshal(map[string]any{"servers": in.Body.ServerList, "submittedBy": ip, "timestamp": isoTime(time.Now())})
	if _, err := a.db.Exec(ctx, `INSERT INTO "Tasks" ("ID", "TaskKind", "TaskData") VALUES ($1, 1, $2)`, uuid.New().String(), data); err != nil {
		return nil, err
	}
	return success(), nil
}

type ReportServerInput struct {
	Body struct {
		ServerID string  `json:"serverId" minLength:"1" maxLength:"64" proto:"1"`
		Reason   string  `json:"reason" minLength:"1" maxLength:"200" proto:"2"`
		Details  *string `json:"details,omitempty" maxLength:"2000" proto:"3"`
	} `proto:"1"`
}

func (a *App) reportServer(ctx context.Context, in *ReportServerInput) (*SuccessOutput, error) {
	ip := ipFrom(ctx)
	if err := a.limits.Check(ctx, ip, "reportServer", time.Minute, 1); err != nil {
		return nil, err
	}
	data, _ := json.Marshal(struct {
		ServerID    string  `json:"serverId"`
		Reason      string  `json:"reason"`
		Details     *string `json:"details,omitempty"`
		SubmittedBy string  `json:"submittedBy"`
		Timestamp   string  `json:"timestamp"`
	}{in.Body.ServerID, in.Body.Reason, in.Body.Details, ip, isoTime(time.Now())})
	if _, err := a.db.Exec(ctx, `INSERT INTO "Tasks" ("ID", "TaskKind", "TaskData") VALUES ($1, 2, $2)`, uuid.New().String(), data); err != nil {
		return nil, err
	}
	return success(), nil
}
