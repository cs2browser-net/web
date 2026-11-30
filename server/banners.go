package main

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
)

//go:embed fonts/arial.ttf
var arialTTF []byte

var arial = func() *truetype.Font {
	f, err := truetype.Parse(arialTTF)
	if err != nil {
		panic(err)
	}
	return f
}()

const siteName = "CS2Browser.net"

type BannerInput struct {
	ServerID string `path:"serverid" doc:"Server ID"`
}

type BannerOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	CacheControl       string `header:"Cache-Control"`
	Body               []byte
}

type bannerData struct {
	name, ip, port, status, mapName string
	players, maxPlayers             int32
	history                         []float64
}

func (a *App) banner(ctx context.Context, id, size string) (*BannerOutput, error) {
	s, err := a.serverDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	b := bannerData{name: "Server Offline", ip: "Unknown", port: "Unknown", status: "offline", mapName: "Unknown"}
	if s != nil && s.ServerData != nil {
		ip, port, _ := strings.Cut(s.Server.Address, ":")
		b = bannerData{
			name: cmp.Or(s.ServerData.Hostname, "Unknown Server"), ip: cmp.Or(ip, "Unknown"), port: cmp.Or(port, "Unknown"),
			status: "online", mapName: cmp.Or(s.ServerData.Map, "Unknown"), players: s.ServerData.PlayersCount, maxPlayers: s.ServerData.MaxPlayers,
		}
		if s.PlayersData != nil {
			b.history = sortedHistory(s.PlayersData.MaxLast24Hours)
		}
	}
	var png []byte
	if size == "big" {
		png, err = bigBanner(b)
	} else {
		png, err = smallBanner(b)
	}
	if err != nil {
		return nil, err
	}
	return &BannerOutput{
		ContentType:        "image/png",
		ContentDisposition: fmt.Sprintf(`inline; filename="banner-%s-%s.png"`, size, id),
		CacheControl:       "public, max-age=" + strconv.Itoa(int(serversTTL.Seconds())),
		Body:               png,
	}, nil
}

func sortedHistory(raw json.RawMessage) []float64 {
	var m map[string]float64
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	keys := slices.Sorted(maps.Keys(m))
	out := make([]float64, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

func truncate(s string, max, keep int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:keep]) + "..."
	}
	return s
}

func face(size float64) font.Face {
	return truetype.NewFace(arial, &truetype.Options{Size: size, Hinting: font.HintingFull})
}

func gradient(x0, y0, x1, y1 float64, stops ...any) gg.Gradient {
	g := gg.NewLinearGradient(x0, y0, x1, y1)
	for i := 0; i < len(stops); i += 2 {
		g.AddColorStop(stops[i].(float64), hex(stops[i+1].(string)))
	}
	return g
}

func hex(s string) color.Color {
	var r, g, b uint8
	fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)
	return color.RGBA{r, g, b, 255}
}

func encodePNG(dc *gg.Context) ([]byte, error) {
	var buf bytes.Buffer
	err := dc.EncodePNG(&buf)
	return buf.Bytes(), err
}

func bigBanner(b bannerData) ([]byte, error) {
	const w, h = 550, 95
	dc := gg.NewContext(w, h)
	dc.SetFillStyle(gradient(0, 0, w, h, 0.0, "#1a1d2e", 0.25, "#0f1419", 0.5, "#0a0d15", 0.75, "#16213a", 1.0, "#0a0d15"))
	dc.DrawRectangle(0, 0, w, h)
	dc.Fill()
	dc.SetColor(hex("#30363d"))
	dc.SetLineWidth(1)
	dc.DrawRectangle(0.5, 0.5, w-1, h-1)
	dc.Stroke()

	dc.SetColor(hex("#00FEED"))
	dc.SetFontFace(face(16))
	dc.DrawString(truncate(b.name, 50, 47), 15, 25)

	stat := func(label, value string, x, y float64, valueColor string) {
		dc.SetColor(hex("#8b949e"))
		dc.SetFontFace(face(10))
		dc.DrawString(strings.ToUpper(label), x, y-2)
		dc.SetColor(hex(valueColor))
		dc.SetFontFace(face(12))
		dc.DrawString(value, x, y+12)
	}
	statusColor := "#ef4444"
	if b.status == "online" {
		statusColor = "#22c55e"
	}
	stat("Server", b.ip+":"+b.port, 15, 55, "#f0f6fc")
	stat("Map", truncate(b.mapName, 9, 9), 150, 55, "#c9d1d9")
	stat("Players", fmt.Sprintf("%d/%d", b.players, b.maxPlayers), 250, 55, "#c9d1d9")
	stat("Status", strings.ToUpper(b.status), 350, 55, statusColor)

	const gx, gy, gw, gh = 430, 10, 110, 45
	dc.SetColor(hex("#21262d"))
	dc.DrawRectangle(gx, gy, gw, gh)
	dc.Fill()
	dc.SetColor(hex("#30363d"))
	dc.DrawRectangle(gx, gy, gw, gh)
	dc.Stroke()

	if len(b.history) > 1 {
		maxVal := float64(b.maxPlayers)
		for _, v := range b.history {
			maxVal = max(maxVal, v)
		}
		px := func(i int) float64 { return gx + 5 + float64(i)/float64(len(b.history)-1)*(gw-10) }
		py := func(i int) float64 {
			if maxVal == 0 {
				return gy + gh - 5
			}
			return gy + gh - 5 - b.history[i]/maxVal*(gh-10)
		}
		dc.SetStrokeStyle(gradient(0, gy, 0, gy+gh, 0.0, "#00FEED", 1.0, "#00B8AA"))
		dc.SetLineWidth(3)
		dc.SetLineCap(gg.LineCapRound)
		dc.SetLineJoin(gg.LineJoinRound)
		dc.MoveTo(px(0), py(0))
		last := len(b.history) - 1
		for i := 1; i <= last; i++ {
			if i == last {
				dc.LineTo(px(i), py(i))
			} else {
				dc.QuadraticTo(px(i), py(i), (px(i)+px(i+1))/2, py(i))
			}
		}
		dc.Stroke()
	}

	dc.SetColor(hex("#8b949e"))
	dc.SetFontFace(face(9))
	dc.DrawString("Last Players - 24H", gx, gy+gh+12)
	dc.SetColor(hex("#00FEED"))
	dc.SetFontFace(face(11))
	dc.DrawString(strings.ToLower(siteName), gx, gy+gh+25)
	return encodePNG(dc)
}

func smallBanner(b bannerData) ([]byte, error) {
	const w, h = 350, 20
	dc := gg.NewContext(w, h)
	dc.SetFillStyle(gradient(0, 0, w, 0, 0.0, "#1a1d2e", 0.5, "#0a0d15", 1.0, "#16213a"))
	dc.DrawRectangle(0, 0, w, h)
	dc.Fill()
	dc.SetColor(color.NRGBA{0, 0xfe, 0xed, 77})
	dc.SetLineWidth(1)
	dc.DrawRectangle(0.5, 0.5, w-1, h-1)
	dc.Stroke()

	name := truncate(b.name, 25, 22)
	dc.SetColor(hex("#00FEED"))
	dc.SetFontFace(face(11))
	dc.DrawString(name, 5, 13)
	nameWidth, _ := dc.MeasureString(name)

	dc.SetColor(hex("#c9d1d9"))
	dc.SetFontFace(face(10))
	mapName := truncate(b.mapName, 18, 15)
	dc.DrawString(mapName, nameWidth+15, 13)
	mapWidth, _ := dc.MeasureString(mapName)
	players := fmt.Sprintf("%d/%d", b.players, b.maxPlayers)
	playersX := nameWidth + 15 + mapWidth + 15
	dc.DrawString(players, playersX, 13)
	playersWidth, _ := dc.MeasureString(players)

	statusX := playersX + playersWidth + 10
	statusColor, label := "#ef4444", "OFFLINE"
	if b.status == "online" {
		statusColor, label = "#22c55e", "ONLINE"
	}
	dc.SetColor(hex(statusColor))
	dc.DrawCircle(statusX+3, 10, 3)
	dc.Fill()
	dc.SetFontFace(face(9))
	dc.DrawString(label, statusX+10, 13)
	return encodePNG(dc)
}
