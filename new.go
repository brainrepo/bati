package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func cmdNew(srcArg, branch string) error {
	src, err := run(srcArg, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	scfg, err := composeConfig(src)
	if err != nil {
		return err
	}
	srcVols, err := sourceVolumes(src, scfg)
	if err != nil {
		return err
	}
	used, err := usedPorts(src, scfg)
	if err != nil {
		return err
	}

	project := slugify(filepath.Base(src) + "-" + branch)
	dst := filepath.Join(filepath.Dir(src), project)
	if _, err := run(src, "git", "worktree", "add", dst, "-b", branch); err != nil {
		return err
	}
	// .env is usually gitignored, but compose interpolation needs it
	if b, err := os.ReadFile(filepath.Join(src, ".env")); err == nil {
		if err := os.WriteFile(filepath.Join(dst, ".env"), b, 0o600); err != nil {
			return err
		}
	}

	// override: new host ports + named volumes replacing src anonymous ones
	overrides := map[string]svcOverride{}
	var extraVols []string
	for svc, s := range scfg.Services {
		var o svcOverride
		for _, p := range s.Ports {
			pub := p.Published
			if pub != "" { // empty = docker picks an ephemeral port, no clash possible
				if _, err := strconv.Atoi(pub); err != nil {
					return fmt.Errorf("service %s: port ranges unsupported (%q)", svc, pub)
				}
				n, err := pickPort(fmt.Sprintf("%s/%s/%d", project, svc, p.Target), used)
				if err != nil {
					return err
				}
				pub = strconv.Itoa(n)
			}
			o.Ports = append(o.Ports, renderPort(p.HostIP, pub, p.Target, p.Protocol))
		}
		declared := map[string]bool{}
		for _, v := range s.Volumes {
			declared[v.Target] = true
		}
		for target := range srcVols[svc] {
			if !declared[target] { // anonymous volume (e.g. redis /data from image VOLUME)
				key := slugify(fmt.Sprintf("bati_%s_%d", svc, len(o.Volumes)))
				o.Volumes = append(o.Volumes, key+":"+target)
				extraVols = append(extraVols, key)
			}
		}
		if o.Ports != nil || o.Volumes != nil {
			overrides[svc] = o
		}
	}
	composeFile, err := findComposeFile(dst)
	if err != nil {
		return err
	}
	ext := filepath.Ext(composeFile)
	ovName := strings.TrimSuffix(composeFile, ext) + ".override" + ext
	ovPath := filepath.Join(dst, ovName)
	if _, err := os.Stat(ovPath); err == nil {
		// ponytail: refuse instead of merging, add merging when a project ships its own override
		return fmt.Errorf("%s already exists (tracked in git?), refusing to overwrite", ovPath)
	}
	if err := os.WriteFile(ovPath, []byte(renderOverride(project, overrides, extraVols)), 0o644); err != nil {
		return err
	}
	if err := excludeFile(src, ovName); err != nil {
		return err
	}

	// pair src volume -> dst volume by (service, mount target)
	dcfg, err := composeConfig(dst)
	if err != nil {
		return err
	}
	pairs := map[string]string{} // dst -> src (volume names, or absolute host paths for binds)
	var stateful []string
	for svc, s := range dcfg.Services {
		for _, v := range s.Volumes {
			if v.Type == "bind" {
				bp, untracked, inRepo, err := ignoredUnder(src, dst, v.Source)
				if err != nil {
					return err
				}
				if !inRepo && !v.ReadOnly {
					fmt.Fprintf(os.Stderr, "warning: %s: bind %s is outside the repo, stays shared\n", svc, v.Source)
				}
				for _, p := range untracked {
					fmt.Fprintf(os.Stderr, "warning: %s: untracked %s not copied (gitignore it if it's data)\n", svc, p)
				}
				maps.Copy(pairs, bp)
				// read-only binds can't change under us, no need to stop the service
				if len(bp) > 0 && !v.ReadOnly && !slices.Contains(stateful, svc) {
					stateful = append(stateful, svc)
				}
				continue
			}
			srcName := srcVols[svc][v.Target]
			if v.Type != "volume" || srcName == "" {
				continue
			}
			d := dcfg.Volumes[v.Source]
			if d.External {
				fmt.Fprintf(os.Stderr, "warning: %s: external volume %s stays shared\n", svc, d.Name)
				continue
			}
			pairs[d.Name] = srcName
			if !slices.Contains(stateful, svc) {
				stateful = append(stateful, svc)
			}
		}
	}

	// placeholders for bind paths: otherwise docker creates a missing bind
	// source as a directory, even when it should be a file
	for d, s := range pairs {
		if filepath.IsAbs(d) {
			if err := placeholder(s, d); err != nil {
				return err
			}
		}
	}
	// compose creates its own volumes/networks and builds images
	if err := runLoud(dst, "docker", "compose", "create"); err != nil {
		return err
	}
	if err := snapshot(src, stateful, pairs); err != nil {
		return err
	}

	fmt.Printf("\nworktree  %s\nproject   %s\n", dst, project)
	for _, svc := range slices.Sorted(maps.Keys(overrides)) {
		for _, p := range overrides[svc].Ports {
			fmt.Printf("  %-10s %s\n", svc, p)
		}
	}
	fmt.Printf("\nnext:  cd %s && docker compose up -d   (or docker compose watch)\n", dst)
	fmt.Println("host access from the worktree: docker compose port <service> <container-port>")
	return nil
}

// snapshot stops the running stateful src services (clean PG shutdown,
// Redis writes its RDB), copies every volume, then restarts them.
func snapshot(src string, stateful []string, pairs map[string]string) error {
	out, err := run(src, "docker", "compose", "ps", "--services", "--status", "running")
	if err != nil {
		return err
	}
	var toStop []string
	for _, s := range strings.Fields(out) {
		if slices.Contains(stateful, s) {
			toStop = append(toStop, s)
		}
	}
	if len(toStop) > 0 {
		if err := runLoud(src, "docker", append([]string{"compose", "stop"}, toStop...)...); err != nil {
			return err
		}
		defer func() {
			if err := runLoud(src, "docker", append([]string{"compose", "start"}, toStop...)...); err != nil {
				fmt.Fprintln(os.Stderr, "warning: source services not restarted:", err)
			}
		}()
	}
	// copy inside a container: same code for volumes and host paths, and
	// cp -a as root keeps the uid/mode written by containers (e.g. postgres 0700)
	for dst, srcVol := range pairs {
		fmt.Printf("clone %s -> %s\n", srcVol, dst)
		args := []string{"run", "--rm", "-v", srcVol + ":/from:ro"}
		if fi, err := os.Stat(srcVol); filepath.IsAbs(srcVol) && err == nil && !fi.IsDir() {
			args = append(args, "-v", filepath.Dir(dst)+":/to", "alpine", "cp", "-a", "/from", "/to/"+filepath.Base(dst))
		} else {
			args = append(args, "-v", dst+":/to", "alpine", "cp", "-a", "/from/.", "/to/")
		}
		if err := runLoud(src, "docker", args...); err != nil {
			return err
		}
	}
	return nil
}

// placeholder creates dst with the same kind (dir or file) as src.
func placeholder(src, dst string) error {
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return os.MkdirAll(dst, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
