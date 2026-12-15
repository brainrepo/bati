# bati

Git worktrees with their own Docker Compose stack.

If several coding agents work on the same project in different worktrees, they all share the same Postgres, Redis and upload volume, so they overwrite each other's data. `bati` creates a worktree with a separate copy of the whole stack:

- **its own compose project**, with its own networks and containers
- **its own host ports**, so stacks can run side by side
- **its own volumes, copied from the source**: database, uploaded files, Redis (anonymous volumes included)
- **its own copy of git-ignored bind-mount data**: for example `./data/pg`, `./uploads`, a single `.env.local`

Agents in the worktree run the usual `docker compose up` / `docker compose watch` and connect to their own copy of the data.

## Requirements

- Go 1.26+ (to build)
- git
- Docker with Compose v2.24+ (for the `!override` tag)
- The project must be a git repository with at least one commit and a compose file (`compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml`)

## Install

```sh
brew install brainrepo/tap/bati   # macOS / Linuxbrew
yay -S bati                       # Arch Linux (AUR)
go build -o bati .                # from source
```

No third-party dependencies: `bati` runs `git` and `docker`.

### Try it with the example app

`example/` is a small Express app with Postgres, Redis and an uploads bind mount. `bati` needs the compose project at the root of its own git repo, so copy it out first:

```sh
cp -r example ~/example && cd ~/example
git init -q && git add -A && git commit -qm init
docker compose up -d
bati new . feat-a
```

## Usage

### Create a worktree

```sh
bati new <source-path> <branch>
```

```sh
$ bati new example feat-a
...
worktree  /path/to/example-feat-a
project   example-feat-a
  app        127.0.0.1:41768:3000/tcp
  postgres   127.0.0.1:45549:5432/tcp
  redis      127.0.0.1:48200:6379/tcp
```

This creates branch `feat-a` in the sibling directory `../example-feat-a` and copies the data from `example`. Use any worktree as `<source-path>` to clone from it instead of the main checkout.

> While the data is copied, the source's stateful services (the ones with volumes) are stopped for a few seconds, then restarted. That gives a consistent copy: Postgres shuts down cleanly and Redis writes its RDB file.

Then:

```sh
cd ../example-feat-a
docker compose up -d        # or: docker compose watch
```

### Get the ports of a worktree

```sh
$ bati ports ../example-feat-a
app 3000 127.0.0.1:41768
postgres 5432 127.0.0.1:45549
redis 6379 127.0.0.1:48200
```

Format: `service container-port host:port`. The ports come from the resolved compose config, so the command works even when the stack is stopped. It's easy to script:

```sh
bati ports ../example-feat-a | awk '$1=="postgres"{print "postgres://app:app@"$3"/app"}'
```

### Remove a worktree

```sh
bati rm ../example-feat-a
```

Stops and removes the containers, networks, volumes and locally built images (`docker compose down -v --remove-orphans --rmi local`), then removes the worktree. Pulled images like `postgres` and `redis` stay.

- The branch is kept. Delete it with `git branch -D feat-a`.
- If the worktree has uncommitted changes, `git worktree remove` fails and nothing is lost.
- `bati` refuses to remove the main checkout.

## How it works

Illustrated walkthrough with diagrams: <https://brainrepo.github.io/bati/>

1. **Reads the compose file** with `docker compose config --format json`. Compose does the parsing, interpolation and path resolution itself.
2. **Finds the source volumes** for each service and mount path: named volumes from the config, anonymous ones (for example Redis `/data`, declared by the image) from `docker inspect` on the existing containers.
   For bind mounts inside the repo, it lists the git-ignored files and directories under the bind path with `git status --ignored`. Those are the ones git doesn't put in a new worktree.
3. **Creates the worktree** in `../<repo>-<branch>`. An untracked `.env` file is copied over.
4. **Writes `docker-compose.override.yml`** in the worktree. Compose loads it automatically. It sets:
   - `name:` to a new project name, so the worktree gets its own networks and volumes
   - `ports: !override` with new host ports
   - named volumes in place of the source's anonymous ones

   The file is added to `.git/info/exclude`, so agents can't commit it.
5. **Runs `docker compose create`** in the worktree, so Compose creates the volumes and networks itself and builds the images.
6. **Copies each volume and ignored bind path** (directory or single file) with `docker run alpine cp -a`, which keeps ownership and permissions (Postgres needs its data dir set to `0700`). The source services with writable mounts are stopped during the copy. Services whose binds are all read-only keep running.

### Port allocation

Each host port is computed from an FNV hash of `project/service/container-port`, in the range 40000-59999. If that port is taken, `bati` tries the next one. "Taken" means one of:

- in use by the source stack
- written in another worktree's override file (so a stopped stack keeps its ports)
- currently bound on `127.0.0.1`

Recreating the same branch gives back the same ports.

### Networking

Service names (`postgres`, `redis`, ...) stay the same inside each worktree, because every project has its own network. Connection strings in the compose file, such as `DATABASE_URL: postgres://app:app@postgres:5432/app`, work without changes. Only processes running on the host need the remapped ports (`bati ports`).

## Limitations

- **Full copy** of every volume. Fast for dev-sized data. A copy-on-write mode (overlayfs on a snapshot volume) could be added if copying gets slow.
- **Bind mounts**, by kind:
  - tracked by git (`.:/app`, `./nginx.conf`): already in the worktree, nothing to copy
  - git-ignored (data, `.env.local`, `node_modules`): copied, directories and single files alike
  - untracked but not ignored (`?? notes.md`): uncommitted work, not copied. A warning is printed; add the path to `.gitignore` if it's data.
  - outside the repo (`/srv/data`, `/var/run/docker.sock`): stay shared between worktrees. Writable ones get a warning.

  A bind on the repo root (`.:/app`) copies every ignored path, `node_modules` included, which can be large.
- **`external: true` volumes** stay shared between worktrees, with a warning.
- **Existing override file:** if the project already has one, `bati new` stops with an error and does not merge.
- **Port ranges** (`"8000-8010:8000-8010"`) are not supported.
- **Parallel runs:** two `bati new` running at the same moment could pick the same port.

## Development

```sh
go test ./...
```
