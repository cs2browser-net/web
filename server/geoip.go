package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	geoQueryCity      byte = 1
	geoStatusOK       byte = 0
	geoStatusNotFound byte = 2
	geoMaxFrameSize        = 16 << 20
)

type Location struct {
	Latitude    float64 `json:"latitude" proto:"1"`
	Longitude   float64 `json:"longitude" proto:"2"`
	CountryCode string  `json:"countryCode" proto:"3"`
}

var fallbackLocation = Location{CountryCode: "ro"}

type geoIP struct {
	addr    string
	timeout time.Duration
	pool    chan *geoConn
}

type geoConn struct{ conn net.Conn }

func envInt(name string, def, lo, hi int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n < lo || n > hi {
		return def
	}
	return n
}

func newGeoIPFromEnv() *geoIP {
	addr := net.JoinHostPort(cmp.Or(os.Getenv("GEOIP_SERVICE_HOST"), "127.0.0.1"), strconv.Itoa(envInt("GEOIP_SERVICE_PORT", 8081, 1, 65535)))
	size := envInt("GEOIP_SERVICE_POOL_SIZE", 6, 1, 128)
	g := &geoIP{addr: addr, timeout: time.Duration(envInt("GEOIP_SERVICE_TIMEOUT_MS", 5000, 100, 120000)) * time.Millisecond, pool: make(chan *geoConn, size)}
	for range size {
		g.pool <- &geoConn{}
	}
	return g
}

func (g *geoIP) Locate(ctx context.Context, ip string) Location {
	loc, err := g.city(ctx, ip)
	if err != nil {
		slog.WarnContext(ctx, "geoip lookup failed", "ip", ip, "err", err)
		return fallbackLocation
	}
	return loc
}

func (g *geoIP) city(ctx context.Context, ip string) (Location, error) {
	if len(ip) == 0 || len(ip) > 255 {
		return Location{}, errors.New("IP length must be between 1 and 255 bytes")
	}
	status, payload, err := g.request(ctx, append([]byte{geoQueryCity, byte(len(ip))}, ip...))
	if err != nil {
		return Location{}, err
	}
	if status == geoStatusNotFound {
		return fallbackLocation, nil
	}
	if status != geoStatusOK {
		return Location{}, fmt.Errorf("status %d", status)
	}
	return parseCity(payload)
}

func (g *geoIP) request(ctx context.Context, frame []byte) (byte, []byte, error) {
	var gc *geoConn
	select {
	case gc = <-g.pool:
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	}
	defer func() { g.pool <- gc }()
	for {
		reused := gc.conn != nil
		status, payload, err := gc.roundTrip(g.addr, g.timeout, frame)
		if err == nil {
			return status, payload, nil
		}
		if gc.conn != nil {
			gc.conn.Close()
			gc.conn = nil
		}
		if !reused {
			return 0, nil, err
		}
	}
}

func (g *geoConn) roundTrip(addr string, timeout time.Duration, frame []byte) (byte, []byte, error) {
	if g.conn == nil {
		conn, err := net.DialTimeout("tcp", addr, timeout)
		if err != nil {
			return 0, nil, err
		}
		g.conn = conn
	}
	if err := g.conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return 0, nil, err
	}
	if _, err := g.conn.Write(frame); err != nil {
		return 0, nil, err
	}
	var header [5]byte
	if _, err := io.ReadFull(g.conn, header[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(header[1:])
	if n > geoMaxFrameSize {
		return 0, nil, fmt.Errorf("GeoIP payload too large: %d bytes", n)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(g.conn, payload); err != nil {
		return 0, nil, err
	}
	return header[0], payload, nil
}

func parseCity(payload []byte) (Location, error) {
	r := payloadReader{b: payload}
	country, _ := r.optString()
	for range 4 {
		r.optString()
	}
	lat, _ := r.optFloat64()
	lon, _ := r.optFloat64()
	r.optString()
	if err := r.done(); err != nil {
		return Location{}, err
	}
	loc := Location{Latitude: finiteOrZero(lat), Longitude: finiteOrZero(lon), CountryCode: strings.ToLower(country)}
	if loc.CountryCode == "" {
		loc.CountryCode = "ro"
	}
	return loc, nil
}

func finiteOrZero(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

type payloadReader struct {
	b   []byte
	err error
}

func (r *payloadReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n > len(r.b) {
		r.err = errors.New("unexpected end of payload")
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *payloadReader) present() bool {
	b := r.take(1)
	if r.err != nil {
		return false
	}
	switch b[0] {
	case 0:
		return false
	case 1:
		return true
	}
	r.err = fmt.Errorf("invalid presence flag: %d", b[0])
	return false
}

func (r *payloadReader) optString() (string, bool) {
	if !r.present() {
		return "", false
	}
	n := r.take(2)
	if r.err != nil {
		return "", false
	}
	s := r.take(int(binary.BigEndian.Uint16(n)))
	if r.err != nil {
		return "", false
	}
	if !utf8.Valid(s) {
		r.err = errors.New("invalid UTF-8 string")
		return "", false
	}
	return string(s), true
}

func (r *payloadReader) optFloat64() (float64, bool) {
	if !r.present() {
		return 0, false
	}
	b := r.take(8)
	if r.err != nil {
		return 0, false
	}
	return math.Float64frombits(binary.BigEndian.Uint64(b)), true
}

func (r *payloadReader) done() error {
	if r.err != nil {
		return r.err
	}
	if len(r.b) != 0 {
		return fmt.Errorf("unexpected trailing bytes: %d", len(r.b))
	}
	return nil
}
