# Deploying Kotomi on a Hetzner VPS

This runs Kotomi on one Hetzner Cloud server with Docker Compose. Caddy sits in
front of it and gets HTTPS certificates from Let's Encrypt automatically. The
database is SQLite in a Docker volume, backed up with `deploy/hetzner/backup.sh`.

Files: `deploy/hetzner/docker-compose.yml`, `Caddyfile`, `.env.example`, `backup.sh`.

## 1. Create the server

In the [Hetzner Cloud Console](https://console.hetzner.cloud/):

1. **Add Server**. Image: **Ubuntu 24.04**. Type: the smallest shared-vCPU plan
   (CX23 x86 or CAX11 Arm) is plenty for a blog's comments. Both architectures work;
   the image is built on the server.
2. Add your **SSH key**. Optionally enable **Backups** (daily server snapshots).
3. Under **Firewalls**, create one that allows inbound TCP 22, 80, 443 and UDP 443
   (HTTP/3), and attach it.

Note the server's IPv4 (and IPv6) address.

## 2. Point a domain at it

Create DNS records for the hostname Kotomi will use, for example
`comments.example.com`:

```
comments.example.com.  A     <server IPv4>
comments.example.com.  AAAA  <server IPv6>
```

Wait until `dig +short comments.example.com` returns the server's address.
Caddy needs this to obtain a certificate.

## 3. Install Docker

```bash
ssh root@<server-ip>
curl -fsSL https://get.docker.com | sh
docker compose version     # Compose v2 is included
```

## 4. Get Kotomi and configure it

```bash
git clone https://github.com/saasuke-labs/kotomi.git /opt/kotomi
cd /opt/kotomi/deploy/hetzner
cp .env.example .env
nano .env
```

Fill in at least:

| Variable | Value |
| --- | --- |
| `KOTOMI_DOMAIN` | `comments.example.com` |
| `ACME_EMAIL` | Your email, for Let's Encrypt notices |
| `SESSION_SECRET` | Output of `openssl rand -hex 32` |
| `CORS_ALLOWED_ORIGINS` | The site(s) that embed the widget, e.g. `https://blog.example.com` |
| `KOTOMI_VERSION` | `$(cat ../../VERSION)`, written out, e.g. `0.1.0-beta.1` |

Compose fixes `DB_PATH`, `PORT`, `ENV=production` and
`AUTH0_CALLBACK_URL=https://$KOTOMI_DOMAIN/callback`, so leave those out.

### Admin panel (optional)

The admin panel (`/admin`) needs Auth0. In your Auth0 tenant, create a
**Regular Web Application** and set:

- Allowed Callback URLs: `https://comments.example.com/callback`
- Allowed Logout URLs: `https://comments.example.com/`

Then put its domain, client ID and secret in `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`,
`AUTH0_CLIENT_SECRET`. Without them Kotomi still serves the API and widget, but
you cannot create sites or configure commenter auth, so for real use you want it.

## 5. Start it

```bash
docker compose up -d --build
docker compose logs -f
```

The first start builds the image (a few minutes on the smallest plan) and Caddy
requests the certificate. Then:

```bash
curl https://comments.example.com/healthz     # {"message":"OK"}
```

Open `https://comments.example.com/admin`, log in, create your site, add allowed
reactions, and configure commenter authentication under the site's **Auth**
page (see `docs/KOTOMI_AUTH.md`). A site with no auth config rejects every new
comment with 401.

## 6. Embed the widget

In your Gengo (or any static site) template:

```html
<link rel="stylesheet" href="https://comments.example.com/static/kotomi.css">
<div id="comments"></div>
<script src="https://comments.example.com/static/kotomi.js"></script>
<script>
  new Kotomi({
    baseUrl: 'https://comments.example.com',
    siteId: 'YOUR_SITE_ID',
    pageId: 'PAGE_ID',
    container: '#comments'
  }).render();
</script>
```

See `docs/GENGO_QUICK_START.md` for a full template.

## Backups

`backup.sh` makes a consistent copy of the live SQLite database (safe while
Kotomi is writing) into `deploy/hetzner/backups/`, gzipped, keeping the newest 14.

```bash
cd /opt/kotomi/deploy/hetzner
./backup.sh
crontab -e
# 15 3 * * * cd /opt/kotomi/deploy/hetzner && ./backup.sh >> backups/backup.log 2>&1
```

Copy the backups off the server too (Hetzner Storage Box, S3, `rsync` to another
machine). Hetzner server backups alone also restore everything, since the
database lives on the server disk.

Restore:

```bash
docker compose stop kotomi
gunzip -k backups/kotomi-<stamp>.db.gz
docker compose run --rm --no-deps --user root -v "$PWD/backups:/backups" \
  --entrypoint sh kotomi -c \
  'cp /backups/kotomi-<stamp>.db /app/data/kotomi.db &&
   rm -f /app/data/kotomi.db-wal /app/data/kotomi.db-shm &&
   chown 1000:1000 /app/data/kotomi.db'
docker compose start kotomi
```

## Updating

Every push to `main` deploys automatically once the secrets below are set
(see [Automatic deploys](#automatic-deploys)). To deploy by hand on the server:

```bash
cd /opt/kotomi
git pull
deploy/hetzner/deploy.sh
```

Or from your own machine, without logging in to the server:

```bash
cp deploy/hetzner/remote.env.example deploy/hetzner/remote.env   # set HETZNER_HOST, HETZNER_USER
deploy/hetzner/deploy-remote.sh             # deploys origin/main
deploy/hetzner/deploy-remote.sh my-branch   # or any pushed branch, tag or commit
```

It asks for confirmation (set `YES=1` to skip), then SSHes in, checks out
that exact commit on the server and runs `deploy.sh`. The server pulls from
GitHub, so push first. `remote.env` is gitignored.

`deploy.sh` backs up the database (if Kotomi is running), rebuilds the image,
restarts the containers, waits for `/healthz`, and prunes old images. The
startup log line `server starting` shows the version and commit.

## Automatic deploys

`.github/workflows/deploy_kotomi.yaml` has a `deploy` job. After the tests and the
Docker build check pass on a push to `main`, it SSHes into the server, resets
`/opt/kotomi` to the pushed commit and runs `deploy/hetzner/deploy.sh`. Nothing
else leaves GitHub: the `.env` file stays on the server. Until the secrets exist
the job is skipped with a notice.

1. On your machine, create a key used only for deploys:

   ```bash
   ssh-keygen -t ed25519 -N "" -C kotomi-deploy -f kotomi-deploy
   ```

2. On the server, allow it. Using a dedicated user is safer than root:

   ```bash
   adduser --disabled-password --gecos "" deploy
   usermod -aG docker deploy
   chown -R deploy:deploy /opt/kotomi
   mkdir -p /home/deploy/.ssh
   cat >> /home/deploy/.ssh/authorized_keys   # paste kotomi-deploy.pub, then Ctrl-D
   chown -R deploy:deploy /home/deploy/.ssh && chmod 700 /home/deploy/.ssh && chmod 600 /home/deploy/.ssh/authorized_keys
   ```

   (Membership in the `docker` group is effectively root on that machine; the
   gain is a separate key you can revoke, not a sandbox.)

3. Pin the server's host key so CI can't be tricked by another machine. On your
   machine, after you have SSHed to the server once:

   ```bash
   ssh-keyscan -H <server-ip>
   ```

   Check the fingerprint matches what the Hetzner console or your first SSH
   login showed.

4. In GitHub: **Settings → Secrets and variables → Actions → New repository secret**:

   | Secret | Value |
   | --- | --- |
   | `HETZNER_HOST` | Server IP or hostname |
   | `HETZNER_USER` | `deploy` (defaults to `root` if unset) |
   | `HETZNER_SSH_KEY` | Contents of the private key file `kotomi-deploy` |
   | `HETZNER_KNOWN_HOSTS` | Output of the `ssh-keyscan` in step 3 (optional but recommended) |

   If the app is not in `/opt/kotomi`, add a repository **variable**
   `HETZNER_APP_DIR` with its path.

5. Delete the local `kotomi-deploy` private key once it is stored in GitHub.

Do the first deploy by hand (section 5 above) so `.env` exists; after that,
merging to `main` is enough. Check the run under the repository's **Actions** tab.

## Notes

- Only Caddy publishes ports (80, 443). Kotomi listens on 8080 inside the
  Compose network.
- Caddy replaces any client-sent `X-Forwarded-For`, so the per-IP rate limits
  (`RATE_LIMIT_GET`, `RATE_LIMIT_POST`) see real client addresses.
- Keep `DB_PROVIDER=sqlite` (Compose sets it). Firestore only covers comments;
  the admin panel and reactions need SQLite.
- CI always runs the tests and the Docker build check; the `deploy` job only runs on pushes to `main` and only when the `HETZNER_*` secrets are set.
