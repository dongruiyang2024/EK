# EK ECS deployment

- Host: `101.37.90.139` (`i-bp1cgr3znqcdryh1beuw`).
- Public origin: `https://ek.syncmind.cn`.
- Server directory: `/data/services/ek`.
- Deployed repository snapshot is `052735e8b321a8ecc5db1a0da1408145661a5a17` on `main`.
- Runtime images are `ek-app:052735e8`, `ek-ui:052735e8`, and the unchanged
  `ek-docreader:804ec516`.
- Services: frontend, app, docreader, ParadeDB, Redis.
- Docker/containerd storage is on the server's `/data` disk.

## Public product presentation

[EK product introduction](https://ek.syncmind.cn/intro) is a standalone HTML
file served by the HTTPS server block in `/etc/nginx/sites-available/ek.syncmind.cn`.
Keep these exact routes when replacing the virtual host.

```nginx
location = /intro {
    alias /var/www/ek/intro.html;
    default_type text/html;
    charset utf-8;
    expires -1;
}

location = /intro/ {
    return 301 /intro;
}
```

For updates, copy only `docs/solutions/EK企业智能知识库产品介绍.html` to a staging
file on the host, then atomically replace `/var/www/ek/intro.html` (mode `0644`).
Compare the SHA-256 of the HTTPS response with the source file. HTML updates
require no Nginx reload or application rebuild. Keep the rest of `docs/` outside
the web root.

## Current release — 2026-12-27

`/data/services/ek/source` links to `releases/052735e8/source`. Only the app
and frontend images changed. The release retains the production environment,
configuration, model connections, storage, and loopback ports. The PostgreSQL,
Redis, and Docreader containers kept their original IDs.

This site still uses its existing access rules and model connections.
`EK_KB_PERMISSIONS_PREVIEW` and `EK_STANDARD` remain off. Migration 129 adds
the permission table without granting or revoking access. Before enabling the
new policy, review existing library ownership and historical answers without
source metadata. Before switching to enterprise billing, provision the enterprise
account, rates and model settings, then verify real usage and charges as described
in the [deployment plan](../../docs/design/ek-independent-deployment-plan.md).

The build used Go 1.27.5, the `anydoc` tag, the unchanged AnyDoc archive from
804ec516, and the matching Debian `libsqlite3-dev` headers in a temporary
build container. Frontend type checks, 25 frontend tests and targeted Go
tests across ten packages passed. The migration ran twice on a restored
database copy. Production reports version `129` with `dirty=false`.

With the backend stopped, the backup script saved the database, files and
configuration in `/data/services/ek/backups/20261227-142841`. The dump and
file archive were checked before switching. Retain that backup, the prior
release at `releases/804ec516` and the corresponding images for recovery.
For a full rollback, follow the database recovery precautions below.

Post-release checks covered public HTML and assets, the presentation, admin
sign-in, invite-only registration, protected APIs, model listings, Redis, and
Word parsing through Docreader. No paid model calls were made. To repeat the
checks on the server, run

```sh
cd /data/services/ek/releases/052735e8
python3 verify-release.py
docker exec -i WeKnora-docreader /app/.venv/bin/python - < verify-docreader.py
/data/services/ek/ekctl ps
```

## Previous release — 2026-11-02

The full application was manually upgraded from the v0.8.3 backend and
`fb97179f` frontend to `804ec516`. No automated deployment pipeline was added.

- Release directory: `/data/services/ek/releases/804ec516`.
- `/data/services/ek/source` now links to that release's `source` directory;
  `ekctl` and the existing backup script continue to use the same paths.
- The backend was compiled with Go 1.27.1 and the `anydoc` build tag, including
  the updated pinned Rust parser. The unchanged BrowserSkill and DuckDB runtime
  assets were retained from the verified base image. Docreader's dependencies
  and protobuf contract were unchanged; its Python source was updated.
- Production `.env`, configuration, resource limits, loopback ports, and named
  volumes were preserved. PostgreSQL and Redis containers were not recreated.
- Migrations 119–128 passed on a restored database copy before deployment.
  Production now reports version `128`, `dirty=false`.
- Consistent pre-upgrade backup, taken with application writers stopped:
  `/data/services/ek/backups/20261102-200917`. The database dump and uploaded-file
  archive were checked before switching versions.
- Previous source/configuration: `releases/804ec516/previous-source`.
  Previous image references: `releases/804ec516/compose.override.before.yml`.
  The previous images remain available locally.

Validation passed: frontend production build and type checks, 12 frontend
tests, 46 Docreader tests, public HTTPS and asset delivery, administrator login,
invitation-only registration, anonymous API rejection, knowledge-base/model/
system/agent/automation/notification APIs, Redis authentication, and a real Word
document parsed through Docreader gRPC. The live system API reports the exact
release commit; public HTML matches the local build. Model inference was not
part of these deployment checks.

Release-specific smoke checks and build logs are stored in the release directory:

```sh
python3 /data/services/ek/releases/804ec516/verify-release.py
/data/services/ek/ekctl ps
```

This was a database upgrade, so the frontend-only rollback instructions below
are insufficient for reverting the full release. A full rollback requires a
maintenance window, the saved source/configuration and images, and restoration
of the matching database/files backup; restoring that backup discards writes
made after it. Restore PostgreSQL into a database created from `template0` to
avoid conflicts with ParadeDB objects inherited from `template1`. Preserve
`SYSTEM_AES_KEY` and do not delete Docker volumes.

## Verified state — 2026-10-21 00:13 Asia/Shanghai

- All five containers are running; app, docreader, and database health checks pass.
- Nginx frontend HTML and built JavaScript/CSS return HTTP 200.
- Administrator login, knowledge-base/model/system APIs, and Redis authentication pass.
- Public registration is invitation-only; unauthenticated protected API calls are rejected.
- Database migration version is 118, with `dirty=false`; `vector=0.8.4` and
  `pg_search=0.25.11` are installed.
- A real Word document was successfully parsed through Docreader's gRPC API.
- Initial backup: `/data/services/ek/backups/20261021-001152`.
- Initial idle memory across the five containers is approximately 426 MiB.
  This does not predict document-processing peaks.
- Data disk has approximately 52 GiB available after removing installation archives.
- Existing SyncMind and Gitea HTTPS endpoints still return HTTP 200.
- **Pending:** no model API credentials were supplied; AI/embedding calls were not tested.

## HTTPS verified — 2026-10-21 08:31 Asia/Shanghai

- DNS resolves `ek.syncmind.cn` to `101.37.90.139`, with no AAAA record.
- HTTPS returns HTTP 200 from the local computer, with successful certificate verification.
- HTTP redirects to HTTPS with status 301.
- Let's Encrypt certificate is valid through 2027-01-18 23:30:02 UTC.
- HTTPS frontend assets, administrator login, protected APIs, registration policy,
  and Redis authentication all pass the deployment smoke checks.
- All five containers remain running; app, docreader, and database are healthy.
- Initial TLS bootstrap timer has disabled itself; `certbot.timer` is active for renewal.

## Operations

```sh
ssh root@101.37.90.139
/data/services/ek/ekctl ps
/data/services/ek/ekctl logs --tail=100 app
/data/services/ek/ekctl up -d --no-build --pull never
```

The effective Compose configuration is the combination of
`source/docker-compose.yml` and `source/compose.override.yml`. The override
pins verified official image digests, limits CPU/memory, rotates Docker logs,
and persists Redis data in a named volume. Configuration secrets are in
`source/.env` (mode `0600`); keep its `SYSTEM_AES_KEY` for restores.

Only loopback ports are published:

- `127.0.0.1:8086`: frontend.
- `127.0.0.1:8087`: backend.

The host Nginx virtual host is `/etc/nginx/sites-available/ek.syncmind.cn`.
API proxying disables buffering and allows WebSocket upgrades.

## Administrator

The bootstrap account is `admin@ek.syncmind.cn` (username `ekadmin`).
Its generated password is stored only in the server's root-readable file:

```sh
cat /data/services/ek/admin-credentials.json
```

Public registration is disabled after account initialization. Use the
administrator UI to manage users. No model API credentials are supplied by
this repository; configure a model provider before testing AI answers,
embeddings, or model-assisted document processing.

## DNS and HTTPS

DNS must contain an A record `ek.syncmind.cn -> 101.37.90.139`.
Do not add an AAAA record unless IPv6 is separately configured.

The initial certificate was issued successfully on 2026-10-21. The
`ek-tls-bootstrap.timer` has stopped and disabled itself after HTTPS verification.
Normal certificate renewal uses the active `certbot.timer`.

```sh
systemctl status certbot.timer
journalctl -u ek-tls-bootstrap.service --no-pager -n 30
cat /data/services/ek/ops/tls-ready
```

For private maintenance access, an SSH tunnel is also available:

```sh
ssh -N -L 18086:127.0.0.1:8086 root@101.37.90.139
# Open http://127.0.0.1:18086
```

## Backup

Run `/data/services/ek/ops/ek-backup.sh` to save a PostgreSQL dump, uploaded
files, deployment configuration, and bootstrap credentials under
`/data/services/ek/backups`. Backups contain secrets and are root-readable.
This is a manual backup script, not a scheduled backup service. For a
consistent backup during active document writes, stop the app first and
restart it after the backup. Copy backups off the ECS for disaster recovery.

Do not run `docker compose down -v`: that deletes the application's data
volumes. Stop only this project with `/data/services/ek/ekctl stop`.

## EK branding release — 2026-10-21

The `codex/ek-brand-v0.8.3` branch starts at the exact deployed v0.8.3 release
revision, not the newer main branch. This avoids a frontend/backend API mismatch
and requires no database migration. The backend, Docreader, and data services
continue to use the pinned official release images described above.

The frontend now provides an EK public home at `/`, authentication at `/login`,
and local help at `/help`. It uses a muted blue-grey palette, an EK wordmark and
favicon, with matching workspace and dark-mode accents. Upstream marketing,
source-repository links, cloud-service promotion, and branded extension/CLI/skill
installation pages are removed from the product navigation. Existing compatibility
identifiers (storage keys, API fields, widget protocol) and license notices remain
intact. Public registration remains invitation-only.

To build on a machine with Node.js 24+:

```sh
cd frontend
npm ci --no-audit --no-fund
VITE_IS_DOCKER=true VITE_FRONTEND_COMMIT="$(git rev-parse --short HEAD)" npm run build
# Transfer only dist/ and Dockerfile.ecs to an ECS release directory, then:
docker build --pull=false --build-arg EK_REVISION=GIT_COMMIT -f Dockerfile.ecs -t ek-ui:GIT_COMMIT .
```

On the ECS, each frontend release is saved under
`/data/services/ek/releases/`. The previous Compose override and image remain
available there for rollback. Update only `services.frontend.image` in
`source/compose.override.yml`, then run:

```sh
/data/services/ek/ekctl up -d --no-deps --no-build --pull never frontend
python3 /data/services/ek/ops/ek-smoke.py
```

Rollback: restore the previous frontend image from the saved override and run the
same `up` command for `frontend` only. Do not replace `.env` or restart databases.

Validation: production build, TypeScript checks, route/help/registration-policy
tests, real administrator sign-in, public home/help/login at desktop and mobile
sizes, primary settings pages, light/dark theme, and HTTPS API smoke checks.
