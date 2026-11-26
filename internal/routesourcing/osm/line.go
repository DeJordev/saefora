package osm

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

const (
	// maxSpurMeters is the longest dangling way pruned from a junction.
	maxSpurMeters = 25.0
	// earthRadiusMeters is the mean Earth radius used for every length.
	earthRadiusMeters = 6371008.8
)

type line struct {
	track  []routecatalog.Coordinate
	length float64
	pruned []Spur
}

// routeWays holds the member ways that form the line, by ascending id.
type routeWays struct {
	ids   []int64
	nodes map[int64][]int64
	roles map[int64]string
	coord map[int64]routecatalog.Coordinate
}

type xmlNode struct {
	ID  int64  `xml:"id,attr"`
	Lat string `xml:"lat,attr"`
	Lon string `xml:"lon,attr"`
}

type xmlWay struct {
	ID    int64 `xml:"id,attr"`
	Nodes []struct {
		Ref int64 `xml:"ref,attr"`
	} `xml:"nd"`
}

type xmlMember struct {
	Type string `xml:"type,attr"`
	Ref  int64  `xml:"ref,attr"`
	Role string `xml:"role,attr"`
}

func (d document) assemble(members []xmlMember) (line, error) {
	ways, err := d.wayIndex()
	if err != nil {
		return line{}, err
	}
	nodes, err := d.nodeIndex()
	if err != nil {
		return line{}, err
	}
	return assemble(members, ways, nodes)
}

func (d document) wayIndex() (map[int64][]int64, error) {
	ways := make(map[int64][]int64, len(d.Ways))
	for _, w := range d.Ways {
		if _, repeated := ways[w.ID]; w.ID <= 0 || repeated {
			return nil, fmt.Errorf("invalid or duplicate osm way id %d", w.ID)
		}
		refs := make([]int64, 0, len(w.Nodes))
		for _, nd := range w.Nodes {
			refs = append(refs, nd.Ref)
		}
		ways[w.ID] = refs
	}
	return ways, nil
}

func (d document) nodeIndex() (map[int64]routecatalog.Coordinate, error) {
	nodes := make(map[int64]routecatalog.Coordinate, len(d.Nodes))
	for _, n := range d.Nodes {
		if _, repeated := nodes[n.ID]; n.ID <= 0 || repeated {
			return nil, fmt.Errorf("invalid or duplicate osm node id %d", n.ID)
		}
		lat, latErr := strconv.ParseFloat(n.Lat, 64)
		lon, lonErr := strconv.ParseFloat(n.Lon, 64)
		if latErr != nil || lonErr != nil || !(lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180) {
			return nil, fmt.Errorf("invalid coordinates for osm node %d", n.ID)
		}
		nodes[n.ID] = routecatalog.Coordinate{Latitude: lat, Longitude: lon}
	}
	return nodes, nil
}

// assemble joins the route's ways into one open path or one cycle.
//
// Ways without a role or with forward or backward form the line; other
// members are ignored. Dangling ways of at most 25 m that leave a junction
// are pruned one at a time, by ascending way id, while that junction still
// has three or more ways. A path starts at its end node with the lowest id;
// a cycle at its lowest junction node, by its lowest way. When forward and
// backward roles contradict that direction, the line is reversed.
func assemble(members []xmlMember, ways map[int64][]int64, nodes map[int64]routecatalog.Coordinate) (line, error) {
	route, err := selectWays(members, ways, nodes)
	if err != nil {
		return line{}, err
	}
	pruned := route.prune()
	chain, forward, err := route.walk()
	if err != nil {
		return line{}, err
	}
	if chain, err = route.orient(chain, forward); err != nil {
		return line{}, err
	}
	if err := checkSimpleChain(chain); err != nil {
		return line{}, err
	}
	track := make([]routecatalog.Coordinate, len(chain))
	for i, id := range chain {
		track[i] = nodes[id]
	}
	meters := length(track)
	if meters == 0 {
		return line{}, invalidTrack("zero-length line")
	}
	return line{track: track, length: meters, pruned: pruned}, nil
}

// The endpoint graph can hide a junction inside a member way.
func checkSimpleChain(chain []int64) error {
	if chain[0] == chain[len(chain)-1] {
		chain = chain[:len(chain)-1]
	}
	seen := make(map[int64]bool, len(chain))
	for _, node := range chain {
		if seen[node] {
			return &Omission{Reason: ReasonDiscontinuousTrack, Detail: fmt.Sprintf("node %d repeats within the line", node)}
		}
		seen[node] = true
	}
	return nil
}

func selectWays(members []xmlMember, ways map[int64][]int64, nodes map[int64]routecatalog.Coordinate) (routeWays, error) {
	route := routeWays{nodes: map[int64][]int64{}, roles: map[int64]string{}, coord: nodes}
	for _, m := range members {
		if m.Type != "way" || m.Role != "" && m.Role != "forward" && m.Role != "backward" {
			continue
		}
		if _, repeated := route.roles[m.Ref]; repeated {
			return routeWays{}, invalidTrack("way %d is repeated", m.Ref)
		}
		refs := ways[m.Ref]
		if len(refs) < 2 {
			return routeWays{}, invalidTrack("way %d is missing", m.Ref)
		}
		if i := slices.IndexFunc(refs, func(id int64) bool { _, ok := nodes[id]; return !ok }); i >= 0 {
			return routeWays{}, invalidTrack("node %d of way %d is missing", refs[i], m.Ref)
		}
		route.ids = append(route.ids, m.Ref)
		route.nodes[m.Ref], route.roles[m.Ref] = refs, m.Role
	}
	if len(route.ids) == 0 {
		return routeWays{}, invalidTrack("no way members")
	}
	slices.Sort(route.ids)
	return route, nil
}

// incidence maps each way end node to its ways, in ascending way id.
func (r routeWays) incidence() map[int64][]int64 {
	ends := map[int64][]int64{}
	for _, id := range r.ids {
		refs := r.nodes[id]
		ends[refs[0]] = append(ends[refs[0]], id)
		ends[refs[len(refs)-1]] = append(ends[refs[len(refs)-1]], id)
	}
	return ends
}

func (r *routeWays) prune() []Spur {
	var pruned []Spur
	for {
		ends := r.incidence()
		i := slices.IndexFunc(r.ids, func(id int64) bool { return r.isSpur(id, ends) })
		if i < 0 {
			return pruned
		}
		pruned = append(pruned, Spur{WayID: r.ids[i], LengthMeters: r.wayLength(r.ids[i])})
		r.ids = slices.Delete(r.ids, i, i+1)
	}
}

func (r routeWays) isSpur(id int64, ends map[int64][]int64) bool {
	refs := r.nodes[id]
	first, last := len(ends[refs[0]]), len(ends[refs[len(refs)-1]])
	return (first == 1) != (last == 1) && max(first, last) >= 3 && r.wayLength(id) <= maxSpurMeters
}

// walk returns the node chain and whether each way runs in its node order.
func (r routeWays) walk() ([]int64, map[int64]bool, error) {
	ends := r.incidence()
	start, err := startNode(ends)
	if err != nil {
		return nil, nil, err
	}
	chain, forward := []int64{start}, map[int64]bool{}
	for cur := start; len(forward) < len(r.ids); {
		next := slices.IndexFunc(ends[cur], func(id int64) bool { _, used := forward[id]; return !used })
		if next < 0 {
			return nil, nil, &Omission{Reason: ReasonDiscontinuousTrack, Detail: "separate components"}
		}
		id := ends[cur][next]
		refs := r.nodes[id]
		forward[id] = refs[0] == cur
		if !forward[id] {
			refs = reversed(refs)
		}
		chain = append(chain, refs[1:]...)
		cur = refs[len(refs)-1]
	}
	return chain, forward, nil
}

func startNode(ends map[int64][]int64) (int64, error) {
	var open []int64
	for node, ways := range ends {
		if len(ways) > 2 {
			return 0, &Omission{Reason: ReasonDiscontinuousTrack, Detail: fmt.Sprintf("node %d joins %d ways", node, len(ways))}
		}
		if len(ways) == 1 {
			open = append(open, node)
		}
	}
	switch len(open) {
	case 0:
		return slices.Min(slices.Collect(maps.Keys(ends))), nil
	case 2:
		return slices.Min(open), nil
	}
	return 0, &Omission{Reason: ReasonDiscontinuousTrack, Detail: fmt.Sprintf("%d open ends", len(open))}
}

// orient keeps the chain when no role contradicts it, reverses it when every
// role does, and rejects roles that contradict each other.
func (r routeWays) orient(chain []int64, forward map[int64]bool) ([]int64, error) {
	agree, disagree := 0, 0
	for id, role := range r.roles {
		if _, used := forward[id]; !used || role == "" {
			continue
		}
		if (role == "forward") == forward[id] {
			agree++
		} else {
			disagree++
		}
	}
	switch {
	case disagree == 0:
		return chain, nil
	case agree == 0:
		return reversed(chain), nil
	}
	return nil, invalidTrack("forward and backward roles contradict each other")
}

func (r routeWays) wayLength(id int64) float64 {
	track := make([]routecatalog.Coordinate, 0, len(r.nodes[id]))
	for _, ref := range r.nodes[id] {
		track = append(track, r.coord[ref])
	}
	return length(track)
}

func reversed(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Reverse(out)
	return out
}

func invalidTrack(format string, args ...any) *Omission {
	return &Omission{Reason: ReasonInvalidTrack, Detail: fmt.Sprintf(format, args...)}
}

func length(track []routecatalog.Coordinate) float64 {
	total := 0.0
	for i := 1; i < len(track); i++ {
		total += haversine(track[i-1], track[i])
	}
	return total
}

func haversine(a, b routecatalog.Coordinate) float64 {
	lat1, lat2 := a.Latitude*math.Pi/180, b.Latitude*math.Pi/180
	dLat, dLon := lat2-lat1, (b.Longitude-a.Longitude)*math.Pi/180
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1)*math.Cos(lat2)*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(min(1, h)))
}
