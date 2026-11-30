package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"strings"
	"testing"
	"time"
)

func row(id, host, mapName, country string, players, max int32, lat, lon float64) ServerRow {
	return ServerRow{
		ServerData: ServerData{ServerID: id, Hostname: host, Map: mapName, PlayersCount: players, MaxPlayers: max, Version: "1.0"},
		Server:     Server{ID: id, Address: "1.2.3.4:27015", Country: country, Latitute: lat, Longitude: lon},
	}
}

func ids(rows []ServerRow) (out []string) {
	for _, r := range rows {
		out = append(out, r.ServerData.ServerID)
	}
	return out
}

func TestEstimatePing(t *testing.T) {
	if got := EstimatePing(1, 1, 0, 5); got != 999 {
		t.Fatalf("unknown user location: got %d, want 999", got)
	}
	if got := EstimatePing(44.43, 26.10, 50.11, 8.68); got < 27 || got > 29 {
		t.Fatalf("Bucharest-Frankfurt: got %d, want about 28", got)
	}
}

func TestServersByGamemode(t *testing.T) {
	servers := []ServerRow{
		row("a", "Best SURF server", "de_dust2", "de", 1, 10, 0, 0),
		row("b", "Some server", "surf_mesa", "de", 1, 10, 0, 0),
		row("c", "bhop heaven", "de_dust2", "de", 1, 10, 0, 0),
		row("d", "bhop heaven", "bhop_arcane", "de", 1, 10, 0, 0),
	}
	if got := ids(serversByGamemode(servers, "surf")); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("surf: got %v", got)
	}
	if got := ids(serversByGamemode(servers, "bunnyhop")); len(got) != 1 || got[0] != "d" {
		t.Fatalf("bunnyhop: got %v", got)
	}
	if got := serversByGamemode(servers, "nope"); len(got) != 0 {
		t.Fatalf("unknown slug: got %v", ids(got))
	}
}

func TestSearchServers(t *testing.T) {
	user := Location{Latitude: 44.43, Longitude: 26.10}
	servers := []ServerRow{
		row("full", "Full", "de_dust2", "de", 10, 10, 50.11, 8.68),
		row("empty", "Empty", "de_dust2", "de", 0, 10, 50.11, 8.68),
		row("us", "Far away", "de_inferno", "us", 5, 10, 40.71, -74.0),
		row("spam", "cs2inspects.com", "de_dust2", "de", 5, 10, 50.11, 8.68),
	}

	got := searchServers(servers, ServerQuery{ShowFullServers: true}, user)
	if got.Count != 3 || ids(got.Servers)[0] != "full" || ids(got.Servers)[2] != "empty" {
		t.Fatalf("default: got %v (count %d)", ids(got.Servers), got.Count)
	}

	got = searchServers(servers, ServerQuery{HideEmptyServers: true, ShowContinents: []string{"eu"}}, user)
	if got.Count != 0 {
		t.Fatalf("hide full and empty, eu only: got %v", ids(got.Servers))
	}

	got = searchServers(servers, ServerQuery{ShowFullServers: true, SearchBarQuery: "far|full", PlayersSort: "asc"}, user)
	if g := ids(got.Servers); len(g) != 2 || g[0] != "us" || g[1] != "full" {
		t.Fatalf("regex search sorted by players: got %v", g)
	}

	got = searchServers(servers, ServerQuery{ShowFullServers: true, SearchBarQuery: "[far"}, user)
	if got.Count != 0 {
		t.Fatalf("invalid regex falls back to text search: got %v", ids(got.Servers))
	}

	got = searchServers(servers, ServerQuery{ShowFullServers: true, ShowPings: []float64{100}}, user)
	if g := ids(got.Servers); len(g) != 2 {
		t.Fatalf("ping <= 100 drops the US server: got %v", g)
	}

	if got = searchServers(servers, ServerQuery{ShowFullServers: true, Page: 1}, user); got.Count != 3 || len(got.Servers) != 0 {
		t.Fatalf("page past the end: got %v (count %d)", ids(got.Servers), got.Count)
	}
}

func TestBuildFilters(t *testing.T) {
	f := buildFilters([]ServerRow{
		row("a", "", "de_dust2", "de", 0, 0, 0, 0),
		row("b", "", "de_dust2", "ro", 0, 0, 0, 0),
		row("c", "", "de_mirage", "Unknown", 0, 0, 0, 0),
	})
	if f.Continents["eu"] != "Europe (2)" || f.Maps["de_dust2"] != "de_dust2 (2)" || f.Versions["1.0"] != "1.0 (3)" {
		t.Fatalf("labels: %+v", f)
	}
	if c := f.Countries["de"]; c.Name != "Germany (1)" || c.Continent != "eu" || c.Count != 1 {
		t.Fatalf("de: %+v", c)
	}
	b, _ := json.Marshal(f.Countries["Unknown"])
	if string(b) != `{"name":"undefined (1)","count":1}` {
		t.Fatalf("unknown country must match the old output: %s", b)
	}
}

func TestServerRowJSONMatchesDrizzle(t *testing.T) {
	b, _ := json.Marshal(ServerRow{})
	want := `{"ServerData":{"serverId":"","hostname":"","map":"","maxPlayers":0,"playersCount":0,"botsCount":0,"version":"","secure":false,"tags":""},` +
		`"Server":{"id":"","address":"","country":"","latitute":0,"longitude":0,"status":0,"lastUpdated":null,"lastStatusUpdate":null}}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
}

func TestCheckServerAddress(t *testing.T) {
	for addr, ok := range map[string]bool{
		"1.2.3.4:27015":          true,
		"play.example.com:27015": true,
		"1.2.3.4":                false,
		"1.2.3.4:0":              false,
		"1.2.3.4:abc":            false,
		"10.1.2.3:27015":         false,
		"172.20.0.1:27015":       false,
		"127.0.0.1:27015":        false,
		"100.64.1.1:27015":       false,
		"169.254.1.1:27015":      false,
		"250.0.0.1:27015":        false,
	} {
		if got := checkServerAddress(addr) == ""; got != ok {
			t.Errorf("%s: allowed=%v, want %v (%s)", addr, got, ok, checkServerAddress(addr))
		}
	}
}

func TestParseCity(t *testing.T) {
	str := func(s string) []byte { return append([]byte{1, 0, byte(len(s))}, s...) }
	payload := append(str("DE"), 0, 0, 0, 0)
	payload = append(payload, 1, 0x40, 0x49, 0, 0, 0, 0, 0, 0)
	payload = append(payload, 0, 0)
	loc, err := parseCity(payload)
	if err != nil || loc != (Location{Latitude: 50, CountryCode: "de"}) {
		t.Fatalf("got %+v, %v", loc, err)
	}
	if _, err := parseCity(append(payload, 7)); err == nil {
		t.Fatal("trailing bytes must fail")
	}
}

func TestBanners(t *testing.T) {
	b := bannerData{name: "A very long server name that does not fit on the banner at all", ip: "1.2.3.4", port: "27015",
		status: "online", mapName: "de_dust2", players: 5, maxPlayers: 10, history: []float64{0, 4, 10, 3}}
	for name, render := range map[string]func(bannerData) ([]byte, error){"big": bigBanner, "small": smallBanner} {
		out, err := render(b)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if w := img.Bounds().Dx(); (name == "big" && w != 550) || (name == "small" && w != 350) {
			t.Fatalf("%s: width %d", name, w)
		}
	}
	if got := sortedHistory(json.RawMessage(`{"2024-01-02 00:00:00": 5, "2024-01-01 00:00:00": 3}`)); len(got) != 2 || got[0] != 3 {
		t.Fatalf("history: %v", got)
	}
}

func TestPageMeta(t *testing.T) {
	a := &App{}
	for p, want := range map[string]PageMeta{
		"/":                 {Title: "CS2Browser.net - Find Counter-Strike 2 servers", Description: pageDescription, Found: true},
		"/metrics/":         {Title: "Metrics & Statistics - CS2Browser.net", Found: true},
		"/gamemode/surf":    {Title: "Surf Servers - CS2Browser.net", Found: true},
		"/gamemode/unknown": {Title: "Gamemode - CS2Browser.net", Found: true},
		"/nope":             {Title: "Page Not Found - CS2Browser.net", Found: false},
		"/gamemode/a/b":     {Title: "Page Not Found - CS2Browser.net", Found: false},
	} {
		got := a.pageMeta(t.Context(), p)
		if got.Title != want.Title || got.Found != want.Found || (want.Description != "" && got.Description != want.Description) {
			t.Errorf("%s: got %+v", p, got)
		}
	}
}

func TestRenderPage(t *testing.T) {
	out := string(renderPage([]byte("<head><!--seo--></head>"), PageMeta{Title: `<b>"x"</b>`, Description: "a & b"}))
	if !strings.Contains(out, "<title>&lt;b&gt;&#34;x&#34;&lt;/b&gt;</title>") || !strings.Contains(out, `content="a &amp; b"`) || strings.Contains(out, "<!--seo-->") {
		t.Fatalf("hostnames must be escaped: %s", out)
	}
}

func TestSitemap(t *testing.T) {
	s := string(sitemap(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	for _, want := range []string{"<loc>https://cs2browser.net</loc>", "<loc>https://cs2browser.net/metrics</loc>", "<loc>https://cs2browser.net/gamemode/boostball</loc>"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(s, "/admin") {
		t.Error("admin must not be in the sitemap")
	}
}
