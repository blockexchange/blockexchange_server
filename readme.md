minetest blockexchange server software

![](https://github.com/blockexchange/blockexchange_server/workflows/docker/badge.svg)
![](https://github.com/blockexchange/blockexchange_server/workflows/jshint/badge.svg)
![](https://github.com/blockexchange/blockexchange_server/workflows/integration_test/badge.svg)
[![Coverage Status](https://coveralls.io/repos/github/blockexchange/blockexchange_server/badge.svg)](https://coveralls.io/github/blockexchange/blockexchange_server)

![Docker Pulls](https://img.shields.io/docker/pulls/blockexchange/blockexchange)
![Docker Image Size (latest by date)](https://img.shields.io/docker/image-size/blockexchange/blockexchange)

IRC: [#bx on Libera Chat](https://web.libera.chat/#bx) (ircs://irc.libera.chat:6697/#bx)

# Overview

Corresponding mod and more information: https://github.com/blockexchange/blockexchange

## Architecture

A single Go binary serves the REST API for the Luanti mod and the webapp, the embedded Vue 3 webapp, and the Luanti wasm client, backed by PostgreSQL.
See [ARCHITECTURE.md](ARCHITECTURE.md) for the architecture diagram and a description of the components, and [AGENTS.md](AGENTS.md) for development conventions.

# Running

## Requirements

* Running postgres database

## Environment variables

Required:
* **PGUSER**
* **PGPASSWORD**
* **PGHOST**
* **PGPORT**
* **PGDATABASE**
* **BLOCKEXCHANGE_KEY** private key to sign the json web tokens with

Optional:
* **NTFY_URL** ntfy server url (for example `https://ntfy.sh`), enables notifications for signups, new schematics and bio changes
* **NTFY_TOPIC** ntfy topic to publish to
* **NTFY_USERNAME** / **NTFY_PASSWORD** optional basic auth credentials for the ntfy server
* **IRC_SERVER** irc server as `host:port` (for example `irc.libera.chat:6697`), enables irc notifications for new schematics
* **IRC_CHANNEL** irc channel to post to (for example `#blockexchange`)
* **IRC_NICK** irc nickname (default: `blockexchange`)
* **IRC_TLS** set to `false` to connect without tls (default: `true`)
* **IRC_SASL_LOGIN** / **IRC_SASL_PASSWORD** optional SASL credentials (nickserv account)
* **IRC_DIGEST_HOUR** utc hour of the daily irc digest with the latest updated schematics (default: `18`, only on the `EXECUTE_JOBS=true` instance)
* **BASE_URL** Application base url, used for redirects (without trailing slash)
* **DEFAULT_ROLE** Role assigned to newly registered users, `DEFAULT` (default) or `ADMIN`
* **CACHE_DIR** Base directory for the caches below, each one goes into its own sub-folder unless it is set explicitly (default in the docker image: `/var/cache/blockexchange`, otherwise unset). The caches survive restarts if this is on a volume and can be shared by several instances (rolling deploys, worker) on the same host
* **WASM_PACK_CACHE_DIR** Cache directory for the game/mod packs of the "Edit Online" client (default: `wasm-packs` in `CACHE_DIR`, or `blockexchange-wasm-packs` in the temp directory, max 2 GB, least recently used packs are removed first)
* **WASM_GIT_CACHE_DIR** Cache directory for the git repositories of the game/mod packs, only the needed commits are fetched (default: `git` in the pack cache directory, max 50 GB, least recently used repositories are removed first)
* **GIT_MEDIA_CACHE_DIR** Cache directory for the git repositories of the git media sources, only the latest commit of the default branch is kept (default: `git-media` in `CACHE_DIR`, or `blockexchange-git-media` in the temp directory)
* **METRICS_ADDR** Listen address for the prometheus `/metrics` endpoint, for example `:9090` (default: served on the main listener on port 8080) — a Grafana dashboard for these metrics is in `monitoring/grafana/blockexchange.json` (a `dashboard.grafana.app/v2beta1` resource, deployed on push to master by the `grafana` workflow with [gcx](https://github.com/grafana/gcx))
* **GITHUB_APP_SECRET** Github app secret key
* **GITHUB_APP_ID** Github app ID
* **DISCORD_APP_SECRET** Discord app secret key
* **DISCORD_APP_ID** Discord app ID
* **MESEHUB_APP_SECRET** Mesehub app secret key
* **MESEHUB_APP_ID** Mesehub app ID

## docker-compose usage

A `docker-compose` example:

```yml
version: "2"

services:
 blockexchange:
  image: blockexchange/blockexchange
  restart: always
  depends_on:
   - postgres
  environment:
   - PGUSER=postgres
   - PGPASSWORD=enter
   - PGHOST=postgres
   - PGDATABASE=postgres
   - PGPORT=5432
   - BLOCKEXCHANGE_NAME=My-Blockexchange
   - BLOCKEXCHANGE_OWNER=yourname
  volumes:
   - "./data/cache:/var/cache/blockexchange"
  ports:
   - "8080:8080"

 postgres:
  image: postgres:12
  restart: always
  environment:
   POSTGRES_PASSWORD: enter
  volumes:
   - "./data/postgres:/var/lib/postgresql/data"
```


# Development

Web- and backend development

**NOTE**: make sure you checked out the submodules too

Prerequisites:
* docker
* docker-compose
* nodejs

```
# install the frontend deps
cd public && npm ci && cd ..

# start the postgres server in the background
docker-compose up -d postgres

# start the blockexchange server
docker-compose up -d blockexchange

# start the luanti server
docker-compose up -d luanti
```

The blockexchange UI is at http://127.0.0.1:8080 and the luanti server is reachable via 127.0.0.1:30000 (udp)

## Serialized mapblock format

The on-disk format

```lua
-- exemplary metadata
metadata = {
	size = {x=16,y=16,z=16},
	node_mapping = {
		["air"] = 126,
		["default:stone"] = 127
	},
	-- block metadata
	metadata = {
		meta = {
			["(0,0,0)"] = {
				inventory = {},
				fields = {}
			}
		},
		timers = {
			["(0,0,0)"] = {
				timeout = 2.0,
				elapsed = 1.4
			}
		}
	}
}

-- node_id's (2 bytes) / param1 (1 byte) / param2 (1 byte)
data = {
	0,0,0,0
	-- etc
}

-- database format
serialized_metadata = minetest.compress(minetest.write_json(metadata), "deflate")
serialized_data = minetest.compress(data, "deflate")
```

Serialized example as json, byte-array is encoded as base64 over the wire:
```json
{
	"data":"eJztwQENAAAMAqAHekijm8MNyEdVVVVVVVVVHX8AAAAAAAAAwLwCfjrAlw",
	"metadata":"eJw1ylsKgCAQRuG9/M8RBdLDbCYGnUJQk9Lognsvid4+OOeGl8SGE4NuJOtl3UAhO1cahMXI6DlGG+aajUycXSLNu4xWC0iptnvHzV5ShwPUD23X4PxxfSjlAYnOIYs",
	"offset_x":0.0,
	"offset_y":0.0,
	"offset_z":0.0,
	"order_id":0.0,
	"schema_id":"3a11f5d5-972c-43b9-a11f-1680af3148d1"
}
```

# License

Code: MIT

## Other assets

* `public/pics/default_mese_crystal.png` CC BY-SA 3.0 https://github.com/minetest/minetest_game
* `public/pics/contentdb.png` GPL v3 https://github.com/minetest/contentdb