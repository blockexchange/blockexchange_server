# Architecture

```mermaid
flowchart LR
    subgraph clients["Clients"]
        mod["Luanti mod<br/>(blockexchange)"]
        browser["Browser<br/>Vue 3 webapp"]
        wasmclient["Luanti wasm client<br/>(Edit / Play Online)"]
    end

    subgraph server["blockexchange server (single Go binary, :8080)"]
        direction TB
        router["HTTP router<br/>gorilla/mux + middleware<br/>(metrics, logging, wasm headers)"]
        static["Embedded assets<br/>public/dist · wasm/runtime"]
        api["api/<br/>handlers · Secure / OptionalSecure (JWT)"]
        core["core/<br/>auth · import · previews ·<br/>media sync · wasm packs"]
        schematic["schematic/<br/>bx · worldedit · mts"]
        dbpkg["db/<br/>repositories (gorm + sql)<br/>embedded migrations"]
        jobs["jobs/<br/>background jobs<br/>(EXECUTE_JOBS=true)"]
        notify["notify/<br/>ntfy · IRC"]
    end

    pg[("PostgreSQL<br/>data · pglock ·<br/>LISTEN/NOTIFY")]

    subgraph external["External services"]
        oauth["OAuth providers<br/>GitHub · ContentDB · Discord ·<br/>Mesehub · Codeberg"]
        cdb["ContentDB<br/>package list"]
        git["Git repositories<br/>(mods, media sources)"]
        luanti["Luanti servers<br/>(media sync)"]
        ntfy["ntfy"]
        irc["IRC"]
        prom["Prometheus / Grafana"]
    end

    mod -- "token · schemaparts · media<br/>(REST, long polling)" --> router
    browser -- "REST /api" --> router
    browser -- "HTML / JS" --> static
    wasmclient -- "packs · websocket proxy" --> router

    router --> api
    router --> static
    api --> core
    api --> dbpkg
    core --> schematic
    core --> dbpkg
    jobs --> core
    jobs --> dbpkg
    api --> notify
    jobs --> notify
    dbpkg --> pg

    api -- "login" --> oauth
    core --> cdb
    core -- "clone / fetch" --> git
    core -- "luanti-client" --> luanti
    notify --> ntfy
    notify --> irc
    prom -- "scrape /metrics" --> router
```

## Components

* **Clients**
  * **Luanti mod** ([blockexchange/blockexchange](https://github.com/blockexchange/blockexchange)): uploads and downloads schematics part by part (`/api/token`, `/api/schemapart*`), uploads node definitions and media files, and long-polls `/api/schema/mtimes` to keep synced schematics up to date.
  * **Webapp** (`public/`): Vue 3 + vite single-page app. It browses and searches schematics, shows the 3D view (`@buckaroobanzay/luanti-viewer`, three.js), and has the admin pages. Its API client is in `public/src/api/`.
  * **Luanti wasm client** (`wasm/runtime`, glue code in `public/src/util/luanti_wasm.ts`): a full Luanti client running in the browser for "Edit Online" / "Play Online". It loads game and mod packs from `/api/schema/{uid}/wasm/*` and connects through a websocket proxy that only reaches this server. It needs the cross-origin isolated `/wasm/` document.
* **Server**: one Go binary. The webapp and the wasm runtime are embedded with `go:embed`; with `WEBDEV=true` the webapp is served from `public/dist` on disk instead.
  * `api/`: HTTP handlers and routes (`routes.go`). `Secure` / `OptionalSecure` check the JWT, which comes from the `Authorization` header (mod) or the session cookie (webapp).
  * `core/`: business logic, including JWT and token handling, schematic import/export, preview rendering (`luanti-golang/maprenderer`), media sync from Luanti servers and git repositories, and building and caching the wasm packs.
  * `schematic/`: format codecs for the bx, WorldEdit (`.we`) and Luanti `.mts` formats.
  * `db/`: repositories over one shared connection pool (gorm and plain SQL). Migrations are embedded and run on startup. Postgres also provides the cluster-wide job locks (pglock) and LISTEN/NOTIFY, which wakes long polls on every instance and relays IRC messages to the worker node.
  * `jobs/`: periodic jobs, each run under a pglock lock. Only instances with `EXECUTE_JOBS=true` run cleanup, previews, media syncs and the IRC digest; every instance runs the stats job.
  * `notify/`: ntfy and IRC notifications.
  * `metrics/`: Prometheus metrics on `/metrics`, or on `METRICS_ADDR` if set. The dashboard is in `monitoring/grafana`.
  * `types/`: shared structs (DB models, API payloads, config from the environment).
