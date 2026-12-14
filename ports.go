package main

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// cmdPorts prints "service container-port host:port" from the resolved
// config (override included), so it works even when the stack is stopped.
func cmdPorts(dir string) error {
	cfg, err := composeConfig(dir)
	if err != nil {
		return err
	}
	for _, svc := range slices.Sorted(maps.Keys(cfg.Services)) {
		for _, p := range cfg.Services[svc].Ports {
			host := cmp.Or(p.HostIP, "0.0.0.0") + ":" + cmp.Or(p.Published, "(ephemeral, see docker compose port)")
			fmt.Printf("%s %d %s\n", svc, p.Target, host)
		}
	}
	return nil
}

var publishedRe = regexp.MustCompile(`(\d+):\d+/(?:tcp|udp)`)

// usedPorts collects ports of the source stack and of every sibling
// worktree's override, so stopped stacks keep their ports reserved.
func usedPorts(src string, cfg composeCfg) (map[int]bool, error) {
	used := map[int]bool{}
	for _, s := range cfg.Services {
		for _, p := range s.Ports {
			if n, err := strconv.Atoi(p.Published); err == nil {
				used[n] = true
			}
		}
	}
	out, err := run(src, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		wt, ok := strings.CutPrefix(line, "worktree ")
		if !ok {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(wt, "*compose.override.y*ml"))
		for _, f := range files {
			b, _ := os.ReadFile(f)
			for _, m := range publishedRe.FindAllStringSubmatch(string(b), -1) {
				n, _ := strconv.Atoi(m[1])
				used[n] = true
			}
		}
	}
	return used, nil
}

const portBase, portRange = 40000, 20000

// pickPort derives a port from hash(seed) so the same worktree/service/port
// gets the same host port when recreated, then probes forward on collision.
// Marks the result as used so sibling ports of this worktree skip it.
func pickPort(seed string, used map[int]bool) (int, error) {
	h := fnv.New32a()
	h.Write([]byte(seed))
	start := int(h.Sum32() % portRange)
	for i := range portRange {
		p := portBase + (start+i)%portRange
		if !used[p] && isFree(p) {
			used[p] = true
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free port in %d-%d", portBase, portBase+portRange-1)
}

// isFree reports whether nothing listens on 127.0.0.1:port right now.
func isFree(port int) bool {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}
