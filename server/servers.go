package main

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

type ServerQuery struct {
	Page             float64   `json:"page" default:"0" minimum:"0" proto:"1"`
	SearchBarQuery   string    `json:"searchBarQuery,omitempty" proto:"2"`
	ShowFullServers  bool      `json:"showFullServers" default:"true" proto:"3"`
	HideEmptyServers bool      `json:"hideEmptyServers" default:"false" proto:"4"`
	ShowPings        []float64 `json:"showPings,omitempty" proto:"5"`
	HidePings        []float64 `json:"hidePings,omitempty" proto:"6"`
	ShowMaps         []string  `json:"showMaps,omitempty" proto:"7"`
	HideMaps         []string  `json:"hideMaps,omitempty" proto:"8"`
	ShowVersions     []string  `json:"showVersions,omitempty" proto:"9"`
	HideVersions     []string  `json:"hideVersions,omitempty" proto:"10"`
	ShowContinents   []string  `json:"showContinents,omitempty" proto:"11"`
	HideContinents   []string  `json:"hideContinents,omitempty" proto:"12"`
	ShowCountries    []string  `json:"showCountries,omitempty" proto:"13"`
	HideCountries    []string  `json:"hideCountries,omitempty" proto:"14"`
	PingSort         string    `json:"pingSort,omitempty" enum:"asc,desc,none" proto:"15"`
	PlayersSort      string    `json:"playersSort,omitempty" enum:"asc,desc,none" proto:"16"`
	Gamemode         string    `json:"gamemode,omitempty" proto:"17"`
	HiddenServers    []string  `json:"hiddenServers,omitempty" proto:"18"`
}

type ServerPage struct {
	Servers []ServerRow `json:"servers" proto:"1"`
	Count   int32       `json:"count" proto:"2"`
}

func EstimatePing(serverLat, serverLon, userLat, userLon float64) int {
	if userLat == 0 || userLon == 0 {
		return 999
	}
	const r = 6371e3
	a1, a2 := serverLat*math.Pi/180, userLat*math.Pi/180
	dt, da := (userLat-serverLat)*math.Pi/180, (userLon-serverLon)*math.Pi/180
	a := math.Sin(dt/2)*math.Sin(dt/2) + math.Cos(a1)*math.Cos(a2)*math.Sin(da/2)*math.Sin(da/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return int(math.Floor(1.92 * (r * c / 1000) / 100))
}

func setOf(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func validPings(pings []float64) []float64 {
	return slices.DeleteFunc(slices.Clone(pings), func(p float64) bool { return !(p > 0 && p <= 250) })
}

func showHide(show, hide map[string]bool, v string) bool {
	return (show == nil || show[v]) && !hide[v]
}

func realPlayers(s ServerRow) int { return int(s.ServerData.PlayersCount - s.ServerData.BotsCount) }

func sign(f float64) int { return cmp.Compare(f, 0) }

func searchServers(all []ServerRow, q ServerQuery, user Location) ServerPage {
	servers := all
	if q.Gamemode != "" {
		servers = serversByGamemode(servers, q.Gamemode)
	}
	hidden := setOf(q.HiddenServers)
	showMaps, hideMaps := setOf(q.ShowMaps), setOf(q.HideMaps)
	showVersions, hideVersions := setOf(q.ShowVersions), setOf(q.HideVersions)
	showContinents, hideContinents := setOf(q.ShowContinents), setOf(q.HideContinents)
	showCountries, hideCountries := setOf(q.ShowCountries), setOf(q.HideCountries)
	showPings, hidePings := validPings(q.ShowPings), validPings(q.HidePings)

	var search *regexp.Regexp
	var term string
	if q.SearchBarQuery != "" {
		var err error
		if search, err = regexp.Compile("(?i)" + q.SearchBarQuery); err != nil {
			term = strings.ToLower(q.SearchBarQuery)
		}
	}

	ping := func(s ServerRow) int {
		return EstimatePing(s.Server.Latitute, s.Server.Longitude, user.Latitude, user.Longitude)
	}

	out := []ServerRow{}
	for _, s := range servers {
		d := s.ServerData
		if hidden[d.ServerID] || strings.Contains(strings.ToLower(d.Hostname), "cs2inspects.com") {
			continue
		}
		if q.HideEmptyServers && d.PlayersCount == 0 {
			continue
		}
		if !q.ShowFullServers && d.PlayersCount >= d.MaxPlayers {
			continue
		}
		if len(showPings) > 0 || len(hidePings) > 0 {
			p := float64(ping(s))
			if slices.ContainsFunc(showPings, func(max float64) bool { return p > max }) ||
				slices.ContainsFunc(hidePings, func(min float64) bool { return p <= min }) {
				continue
			}
		}
		if !showHide(showMaps, hideMaps, d.Map) || !showHide(showVersions, hideVersions, d.Version) ||
			!showHide(showContinents, hideContinents, countryToContinent[strings.ToLower(s.Server.Country)]) ||
			!showHide(showCountries, hideCountries, s.Server.Country) {
			continue
		}
		if search != nil && !search.MatchString(d.Hostname) && !search.MatchString(d.Tags) && !search.MatchString(s.Server.Address) {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(d.Hostname), term) && !strings.Contains(strings.ToLower(d.Tags), term) &&
			!strings.Contains(strings.ToLower(s.Server.Address), term) {
			continue
		}
		out = append(out, s)
	}

	pingSort := q.PingSort != "" && q.PingSort != "none"
	playersSort := q.PlayersSort != "" && q.PlayersSort != "none"
	switch {
	case pingSort || playersSort:
		slices.SortStableFunc(out, func(a, b ServerRow) int {
			result := 0
			if playersSort {
				if q.PlayersSort == "asc" {
					result += realPlayers(a) - realPlayers(b)
				} else {
					result += realPlayers(b) - realPlayers(a)
				}
			}
			if pingSort {
				if q.PingSort == "asc" {
					result += ping(a) - ping(b)
				} else {
					result += ping(b) - ping(a)
				}
			}
			return result
		})
	case q.Gamemode == "zombie-escape":
		slices.SortStableFunc(out, func(a, b ServerRow) int {
			if realPlayers(a) == 0 && realPlayers(b) == 0 {
				return ping(a) - ping(b)
			}
			return realPlayers(b) - realPlayers(a)
		})
	default:
		slices.SortStableFunc(out, func(a, b ServerRow) int { return defaultOrder(realPlayers(a), realPlayers(b), ping(a), ping(b)) })
	}

	page := ServerPage{Count: int32(len(out)), Servers: []ServerRow{}}
	start := int(q.Page * serversPerPage)
	if start < len(out) {
		page.Servers = out[start:min(start+serversPerPage, len(out))]
	}
	return page
}

func defaultOrder(playersA, playersB, pingA, pingB int) int {
	const high, medium, low = 150, 80, 40
	switch {
	case pingA > high && pingB <= high:
		return 1
	case pingB > high && pingA <= high:
		return -1
	case playersA == 0 && playersB == 0:
		return pingA - pingB
	case playersA == 0 && playersB > 0:
		return 1
	case playersB == 0 && playersA > 0:
		return -1
	case pingA <= low && pingB > medium:
		return -1
	case pingB <= low && pingA > medium:
		return 1
	}
	pingDiff := pingA - pingB
	playerDiff := playersB - playersA
	switch abs := max(pingDiff, -pingDiff); {
	case abs <= 20:
		return playerDiff
	case abs <= 50:
		return sign(float64(pingDiff)*0.4 + float64(playerDiff)*1.5)
	}
	return sign(float64(pingDiff)*0.8 + float64(playerDiff)*0.4)
}

type gamemodeRule struct {
	field string
	text  string
}

type gamemodeSpec struct {
	name     string
	searchBy []string
	text     []string
	andRules []gamemodeRule
}

var gamemodes = map[string]gamemodeSpec{
	"zombie-escape": {name: "Zombie Escape", searchBy: []string{"Map", "Hostname"}, text: []string{"Zombie Escape", "ze_"}},
	"surf":          {name: "Surf", searchBy: []string{"Map", "Hostname"}, text: []string{"surf", "surf_"}},
	"bunnyhop":      {name: "BunnyHop", searchBy: []string{"Map", "Hostname"}, text: []string{"bhop", "bhop_"}, andRules: []gamemodeRule{{"Map", "bhop_"}}},
	"kz":            {name: "KZ", searchBy: []string{"Map"}, text: []string{"kz_"}},
	"deathmatch":    {name: "DeathMatch", searchBy: []string{"Hostname", "Map"}, text: []string{"Deathmatch", "DM", "dm_"}},
	"retake":        {name: "Retake", searchBy: []string{"Hostname", "Map"}, text: []string{"retake", "retakes_", "retake_"}},
	"public":        {name: "Public", searchBy: []string{"Hostname"}, text: []string{"Public"}},
	"awp":           {name: "AWP", searchBy: []string{"Map", "Hostname"}, text: []string{"awp_", "awp"}},
	"aim":           {name: "AIM", searchBy: []string{"Map", "Hostname"}, text: []string{"aim_", "aim"}},
	"jailbreak":     {name: "Jailbreak", searchBy: []string{"Map", "Hostname"}, text: []string{"jb_", "jailbreak"}},
	"danger-zone":   {name: "Danger Zone", searchBy: []string{"Map"}, text: []string{"dz_"}},
	"zombiemod":     {name: "ZombieMod", searchBy: []string{"Map", "Hostname"}, text: []string{"zm_", "zombie"}},
	"pistol-retake": {name: "Pistol Retake", searchBy: []string{"Hostname"}, text: []string{"Pistol Retake"}},
	"arena":         {name: "Arena", searchBy: []string{"Map", "Hostname"}, text: []string{"am_", "arena"}},
	"prophunt":      {name: "PropHunt", searchBy: []string{"Hostname"}, text: []string{"Prop Hunt", "Prophunt", "PropHunt"}},
	"scoutzknivez":  {name: "ScoutzKnivez", searchBy: []string{"Map"}, text: []string{"scoutzknivez_"}},
	"ttt":           {name: "TTT", searchBy: []string{"Map", "Hostname"}, text: []string{"ttt_", "Trouble in Terrorist Town"}},
	"minigames":     {name: "MiniGames", searchBy: []string{"Map", "Hostname"}, text: []string{"mg_", "minigame", "mini games"}},
	"1v1":           {name: "1v1", searchBy: []string{"Map", "Hostname"}, text: []string{"am_", "duels_", "1v1"}},
	"gungame":       {name: "GunGame", searchBy: []string{"Hostname", "Map"}, text: []string{"Gungame", "Gun Game", "GunGame", "gun game", "gg_"}},
	"5v5":           {name: "5v5", searchBy: []string{"Hostname"}, text: []string{"5v5"}},
	"combat-surf":   {name: "Combat Surf", searchBy: []string{"Hostname", "Map"}, text: []string{"Surf combat", "Combat Surf", "Surf Combat", "Combat surf", "combat surf", "surf combat"}},
	"hns":           {name: "HNS", searchBy: []string{"Map", "Hostname"}, text: []string{"hns_", "Hide and Seek"}},
	"only-knife":    {name: "Only Knife", searchBy: []string{"Hostname"}, text: []string{"Only Knife"}},
	"deathrun":      {name: "DeathRun", searchBy: []string{"Map", "Hostname"}, text: []string{"deathrun_", "dr_"}},
	"warcraft":      {name: "Warcraft", searchBy: []string{"Hostname"}, text: []string{"Warcraft"}},
	"maniac":        {name: "Maniac", searchBy: []string{"Hostname"}, text: []string{"Manian"}},
	"duels":         {name: "Duels", searchBy: []string{"Map", "Hostname"}, text: []string{"duels_", "1v1"}},
	"fight-yard":    {name: "Fight Yard", searchBy: []string{"Map", "Hostname"}, text: []string{"fy_", "fys_", "Fight Yard"}},
	"execute":       {name: "Execute", searchBy: []string{"Map", "Hostname"}, text: []string{"am_", "execute"}},
	"melon-racer":   {name: "Melon Racer", searchBy: []string{"Map", "Hostname"}, text: []string{"melon_racer", "Melon Racer"}},
	"boostball":     {name: "Boostball", searchBy: []string{"Map", "Hostname"}, text: []string{"boostball_", "Boostball"}},
}

func (r gamemodeRule) match(d ServerData) bool {
	text := strings.ToLower(r.text)
	if r.field == "Map" {
		return strings.HasPrefix(strings.ToLower(d.Map), text)
	}
	return strings.Contains(strings.ToLower(d.Hostname), text)
}

func serversByGamemode(servers []ServerRow, slug string) []ServerRow {
	spec, ok := gamemodes[slug]
	if !ok {
		return []ServerRow{}
	}
	out := []ServerRow{}
	for _, s := range servers {
		primary := false
		for _, field := range spec.searchBy {
			for _, text := range spec.text {
				primary = primary || gamemodeRule{field, text}.match(s.ServerData)
			}
		}
		if primary && !slices.ContainsFunc(spec.andRules, func(r gamemodeRule) bool { return !r.match(s.ServerData) }) {
			out = append(out, s)
		}
	}
	return out
}

type CountryFilter struct {
	Name      string `json:"name" proto:"1"`
	Count     int32  `json:"count" proto:"2"`
	Continent string `json:"continent,omitempty" proto:"3"`
}

type Filters struct {
	Continents map[string]string        `json:"continents" proto:"1"`
	Countries  map[string]CountryFilter `json:"countries" proto:"2"`
	Maps       map[string]string        `json:"maps" proto:"3"`
	Versions   map[string]string        `json:"versions" proto:"4"`
}

func buildFilters(servers []ServerRow) Filters {
	versions, maps, countries, continents := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for _, s := range servers {
		versions[s.ServerData.Version]++
		maps[s.ServerData.Map]++
		countries[s.Server.Country]++
	}
	f := Filters{Continents: map[string]string{}, Countries: map[string]CountryFilter{}, Maps: map[string]string{}, Versions: map[string]string{}}
	for code, n := range countries {
		name, ok := countryNames[strings.ToLower(code)]
		if !ok {
			name = "undefined"
		}
		continent := countryToContinent[strings.ToLower(code)]
		f.Countries[code] = CountryFilter{Name: fmt.Sprintf("%s (%d)", name, n), Count: int32(n), Continent: continent}
		if continent != "" {
			continents[continent] += n
		}
	}
	for code, n := range continents {
		f.Continents[code] = fmt.Sprintf("%s (%d)", cmp.Or(continentNames[code], code), n)
	}
	for m, n := range maps {
		f.Maps[m] = fmt.Sprintf("%s (%d)", m, n)
	}
	for v, n := range versions {
		f.Versions[v] = fmt.Sprintf("%s (%d)", v, n)
	}
	return f
}

var continentNames = map[string]string{
	"eu": "Europe", "na": "North America", "sa": "South America", "as": "Asia", "af": "Africa", "oc": "Oceania",
}

var countryToContinent = func() map[string]string {
	m := map[string]string{}
	for continent, codes := range map[string]string{
		"eu": "ad al at by be ba bg hr cy cz dk ee fi fr de gr hu is ie it xk lv li lt lu mt md mc me nl mk no pl pt ro ru sm rs sk si es se ch ua gb va",
		"na": "ca us mx gt bz sv hn ni cr pa",
		"sa": "ar bo br cl co ec gy py pe sr uy ve gf",
		"as": "af am az bh bd bt bn kh cn ge in id ir iq il jp jo kz kw kg la lb my mv mn mm np kp om pk ps ph qa sa sg kr lk sy tw tj th tr tm ae uz vn ye",
		"af": "dz ao bj bw bf bi cm cv cf td km cg cd ci dj eg gq er et ga gm gh gn gw ke ls lr ly mg mw ml mr mu ma mz na ne ng rw st sn sc sl so za ss sd sz tz tg tn ug zm zw",
		"oc": "au fj ki mh fm nr nz pw pg ws sb to tv vu",
	} {
		for _, code := range strings.Fields(codes) {
			m[code] = continent
		}
	}
	return m
}()
