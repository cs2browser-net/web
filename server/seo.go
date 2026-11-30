package main

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/swiftly-headquarters/minato/server"
	"github.com/swiftly-headquarters/minato/web"
)

const (
	siteURL         = "https://cs2browser.net"
	gameName        = "Counter-Strike 2"
	pageDescription = "Discover and join " + gameName + " servers worldwide. Browse CS2 servers by gamemode, location, ping, and player count. Find the perfect CS2 server for competitive matches, casual games, and community servers."
)

type PageMeta struct {
	Title       string `json:"title" proto:"1"`
	Description string `json:"description" proto:"2"`
	Found       bool   `json:"found" proto:"3"`
}

var staticPages = []struct {
	path string
	meta PageMeta
}{
	{"/", PageMeta{siteName + " - Find " + gameName + " servers", pageDescription, true}},
	{"/favorites", PageMeta{"Favorite Servers - " + siteName, "View your favorite " + gameName + " servers. Quick access to your most played " + gameName + " servers and communities.", true}},
	{"/hidden-servers", PageMeta{"Hidden Servers - " + siteName, "Manage your hidden " + gameName + " servers. View and unhide CS2 servers you've chosen to filter from your search results.", true}},
	{"/metrics", PageMeta{"Metrics & Statistics - " + siteName, "View detailed statistics and metrics for " + gameName + " servers. Track player counts, server trends, and " + gameName + " community analytics.", true}},
	{"/api-docs", PageMeta{"API Documentation - " + siteName, pageDescription, true}},
	{"/changelog", PageMeta{"Changelog - " + siteName, "View the latest updates, features, and improvements to " + siteName + ". Stay informed about new features, bug fixes, and enhancements to the CS2 server browser.", true}},
	{"/contact", PageMeta{"Contact Us - " + siteName, "Get in touch with the " + siteName + " team. Send us your feedback, questions, or suggestions about our " + gameName + " server browser.", true}},
	{"/donate", PageMeta{"Donate - " + siteName, "Support " + siteName + " development and help us maintain the best " + gameName + " server browser. Your donations keep the service running.", true}},
	{"/group", PageMeta{"Swiftly Group - " + siteName, "Learn about Swiftly Group, the team behind " + siteName + " and Swiftly " + gameName + " plugin framework. Discover our " + gameName + " development projects.", true}},
	{"/admin", PageMeta{"Admin - " + siteName, "Admin dashboard for managing " + gameName + " servers.", true}},
}

func (a *App) pageMeta(ctx context.Context, p string) PageMeta {
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	for _, sp := range staticPages {
		if sp.path == p {
			return sp.meta
		}
	}
	if slug, ok := strings.CutPrefix(p, "/gamemode/"); ok && !strings.Contains(slug, "/") {
		spec, ok := gamemodes[slug]
		if !ok {
			return PageMeta{"Gamemode - " + siteName, pageDescription, true}
		}
		return PageMeta{spec.name + " Servers - " + siteName,
			fmt.Sprintf("Find the best %[1]s %[2]s servers. Browse and join %[1]s %[2]s servers by location, ping, and player count.", gameName, spec.name), true}
	}
	if id, ok := strings.CutPrefix(p, "/server/"); ok && id != "" && !strings.Contains(id, "/") {
		s, err := a.serverDetail(ctx, id)
		switch {
		case err != nil:
			return PageMeta{"Server - " + siteName, pageDescription, true}
		case s == nil || s.ServerData == nil:
			return PageMeta{"Server Not Found - " + siteName, pageDescription, true}
		}
		return PageMeta{s.ServerData.Hostname + " - " + siteName,
			fmt.Sprintf("Join %s playing %s. Server IP: %s. View detailed server information, player count, and connect directly.", s.ServerData.Hostname, s.ServerData.Map, s.Server.Address), true}
	}
	return PageMeta{"Page Not Found - " + siteName, pageDescription, false}
}

type PageMetaInput struct {
	Path string `query:"path" required:"true" maxLength:"512" doc:"Page path, e.g. /server/{id}" proto:"1"`
}

type PageMetaOutput struct {
	Body PageMeta `proto:"1"`
}

func (a *App) getPageMeta(ctx context.Context, in *PageMetaInput) (*PageMetaOutput, error) {
	return &PageMetaOutput{Body: a.pageMeta(ctx, in.Path)}, nil
}

func webApp(app *App, dev bool) http.Handler {
	if dev {
		h, err := web.Proxy("http://localhost:5173")
		if err != nil {
			log.Fatal(err)
		}
		return h
	}
	build, err := fs.Sub(dist, "dist/web")
	if err != nil {
		log.Fatal(err)
	}
	index, err := fs.ReadFile(build, "index.html")
	if err != nil || !bytes.Contains(index, []byte("<!--seo-->")) {
		log.Fatal("the web app is not built into server/dist/web: run `pnpm build` in web, then rebuild the server")
	}
	files := web.Static(build, web.Config{Immutable: "/assets/"})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isPage := (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			path.Ext(r.URL.Path) == "" && !strings.HasPrefix(r.URL.Path, "/api/")
		if !isPage {
			files.ServeHTTP(w, r)
			return
		}
		meta := app.pageMeta(r.Context(), r.URL.Path)
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		if !meta.Found {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write(renderPage(index, meta))
	})
}

func renderPage(index []byte, m PageMeta) []byte {
	t, d := html.EscapeString(m.Title), html.EscapeString(m.Description)
	tags := fmt.Sprintf(`<title>%[1]s</title>
    <meta name="description" content="%[2]s" />
    <meta property="og:title" content="%[1]s" />
    <meta property="og:description" content="%[2]s" />
    <meta name="twitter:title" content="%[1]s" />
    <meta name="twitter:description" content="%[2]s" />`, t, d)
	return bytes.Replace(index, []byte("<!--seo-->"), []byte(tags), 1)
}

func registerCrawlerFiles(api *server.API) {
	server.Handle(api, "GET /robots.txt", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "User-Agent: *\nAllow: /\nDisallow: /private/\n\nHost: %[1]s\nSitemap: %[1]s/sitemap.xml\n", siteURL)
	}))
	server.Handle(api, "GET /sitemap.xml", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Write(sitemap(time.Now()))
	}))
}

func sitemap(now time.Time) []byte {
	var b bytes.Buffer
	lastmod := now.UTC().Format(time.RFC3339)
	url := func(p, priority string) {
		fmt.Fprintf(&b, "<url><loc>%s%s</loc><lastmod>%s</lastmod><changefreq>daily</changefreq><priority>%s</priority></url>\n", siteURL, p, lastmod, priority)
	}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, sp := range staticPages {
		if sp.path != "/admin" {
			url(strings.TrimSuffix(sp.path, "/"), "0.7")
		}
	}
	for _, slug := range slices.Sorted(maps.Keys(gamemodes)) {
		url("/gamemode/"+slug, "0.8")
	}
	b.WriteString("</urlset>\n")
	return b.Bytes()
}
