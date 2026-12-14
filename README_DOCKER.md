# Deploying the surveys (Umfragen) on a Synology NAS (or any Docker system)

The app runs as two containers from images on GitHub Container Registry (GHCR):

- **backend** (`ghcr.io/frankandreas/family-survey-backend`): the API, with the SQLite database in `./data`
- **frontend** (`ghcr.io/frankandreas/family-survey-frontend`): nginx serving the app on port 8080 inside the
  container, forwarding `/api` to the backend

Same setup as the other family apps, so all of them run side by side on one NAS (surveys **8092**). Check that 8092 is
free on your NAS first (`sudo docker ps --format '{{.Ports}}'`), or pick another `PORT`.

## Prerequisites

- A Synology NAS with **Container Manager** (Docker) installed.
- SSH access to the NAS (**Control Panel → Terminal & SNMP → Enable SSH**).
- The family hub running on the same NAS (below).
- If the GitHub repository or its packages are **private**, a GitHub token with `read:packages` on the NAS
  (`sudo docker login ghcr.io`).

## Installation

1. **Choose the user the app runs as.** Reuse the DSM user of the other family apps (e.g. `familyapps`) and look up its
   IDs over SSH: `id familyapps` (e.g. `uid=1031(familyapps) gid=100(users)`). Skip this to run as the image's
   built-in user (999:999).
2. **Prepare the folder.** Create `/volume1/docker/survey`, upload `docker-compose.yml` into it **renamed to
   `compose.yaml`**, and create the data folder, **owned by the app's user** (PUID/PGID): the backend never runs as
   root and cannot write to a folder it doesn't own, so it would not start.
   ```bash
   cd /volume1/docker/survey
   sudo mkdir -p data
   sudo chown -R 1031:100 data    # the IDs from step 1, or 999:999
   ```
3. **Create `.env`** (see `.env.example` for all settings):
   ```bash
   printf 'PUID=1031\nPGID=100\nPORT=8092\nHUB_URL=http://<NAS_IP>:8086\nHUB_PUBLIC_URL=https://home.local.<domain>\n' | sudo tee .env
   sudo chmod 600 .env
   ```
4. **Start** it:
   ```bash
   sudo docker-compose pull
   sudo docker-compose up -d
   ```
5. **Open** `https://umfragen.local.<domain>` once [HTTPS at home](#https-at-home-recommended) is set up: the family
   hub's login cookie only reaches addresses under `local.<domain>`.

### Logging in: the family hub

The surveys have no PINs of their own: the family logs in at the family hub (FrankAndreas/family-hub), which runs on
the same NAS.

1. In the hub's **Einstellungen → Apps**, add a tile for the surveys: name **Umfragen** (English: Surveys), icon
   **🗳️**, the **app key `survey`** (the backend's `HUB_APP_KEY`; it must be exactly the same), its address
   (`https://umfragen.local.<domain>`), and tick everyone who may use it (parents and children alike: anyone can ask
   a question). Whoever is not ticked sees "No access". Names, roles (parent, child) and languages all come from
   the hub.
2. **`HUB_URL`** is how the *backend* reaches the hub, from container to container over the LAN
   (`http://<NAS_IP>:8086`); **`HUB_PUBLIC_URL`** is where the *browser* is sent to log in and out
   (`https://home.local.<domain>`). They are different on purpose: the first never leaves the NAS, the second must
   work in a browser.
3. Everyone who may use the surveys can start surveys and answer those they were asked. Nobody sees a survey they
   weren't asked to answer or didn't start. "Log out" here logs out in the hub (and so in every family app).

Without `HUB_URL` the backend refuses every login.

### Where the data is

`./data` holds everything worth keeping: the database `survey.db` (surveys, rounds and answers). **Back up the whole
folder** (e.g. with Hyper Backup); the update script also keeps a database backup in `db-backups/` before each update.

### HTTPS at home (recommended)

Browsers log in at the hub and the login cookie only reaches addresses under `local.<domain>`, so the surveys need
their own name there, with HTTPS. If the hub already runs at `https://home.local.<domain>`, the steps below are all
that is left; otherwise do these once for the whole family:

- **DNS:** in your DNS provider (or the router), point `*.local.<domain>` (a wildcard) to the NAS's address `<NAS_IP>`.
- **Certificate:** issue a wildcard certificate for `*.local.<domain>` (**Control Panel → Security → Certificate → Add**,
  Let's Encrypt with the DNS challenge, or import one) and keep it as the one for all the family apps.

Then the reverse proxy entry, the only part that is new for this app:

1. **Control Panel → Login Portal → Advanced → Reverse Proxy → Create**: source HTTPS, `umfragen.local.<domain>`,
   port 443, **Enable HSTS**; destination HTTP, `localhost`, port 8092.
2. **Control Panel → Security → Certificate → Settings**: pick the `*.local.<domain>` certificate for the new entry.
3. Open `https://umfragen.local.<domain>` on the phones and save it to the home screen.

### From outside: Cloudflare Tunnel and Access (optional)

Away from home the family logs in with Cloudflare Access (an e-mail code); the surveys pass that login on to the
family hub, which knows each person by their **confirmed** e-mail address there.

1. **Tunnel route.** **Zero Trust → Networks → Connectors → Cloudflare Tunnels** → the NAS's tunnel → **Published
   application routes → Add**: subdomain `umfragen`, your domain, path empty, service `HTTP`, URL `<NAS_IP>:8092`.
2. **Access application.** **Access controls → Applications → Create new application → Public DNS**: subdomain
   `umfragen`, your domain, path empty, with the family's policy (the one the other apps use, allowing the family's
   e-mail addresses). Note its **Application Audience (AUD) Tag**.
3. **The hub:** add that AUD tag to `CF_AUDIENCE` in the hub's `.env` (comma-separated, next to the others) and restart
   the hub; give the surveys' tile the outside address `https://umfragen.<domain>`, so it shows outside.
4. Everyone who uses it from outside needs a **confirmed** e-mail address in the hub (the one Cloudflare's code is
   sent to). Unknown addresses see "No access".

Never publish step 1 without step 2: the Access application is what keeps strangers out.

"Log out" from outside ends the Cloudflare login (`/cdn-cgi/access/logout`), for every family app at once.

## Automatic updates

`scripts/nas-update.sh` checks for new images and installs them, the same way as in the other family apps:
- it pulls the images
- if there is a new one, it backs up the database to `db-backups/`, keeps the old images as
  `:previous` and restarts the app
- it waits until the backend is healthy, logging to `logs/update.log`

1. Copy `scripts/nas-update.sh` into `/volume1/docker/survey` and make it executable (or let
   `scripts/deploy-nas.sh` upload it):
   ```bash
   sudo chmod +x /volume1/docker/survey/nas-update.sh
   sudo /volume1/docker/survey/nas-update.sh     # should end with "Up to date" or "Update complete"
   ```
2. In **Control Panel → Task Scheduler → Create → Scheduled Task → User-defined script**:
   - user **root**
   - daily, a few minutes apart from the other apps' updates (e.g. 04:10)
   - command `bash /volume1/docker/survey/nas-update.sh`

If the images are private, log in to the registry once as root:
`sudo docker login ghcr.io -u <github-user>` with a token that has `read:packages`.

To deploy right away from your computer:
```bash
cp .deploy.env.example .deploy.env   # once; then set NAS_HOST and NAS_DIR
scripts/deploy-nas.sh
```

### Updating to drafts

The update that brings drafts changes one column in the database (a round may have no start date yet), applied by the
backend when it starts. Existing surveys stay as they are; the database backup the update script takes is enough.

### Updating to the picture surveys

The update that brings picture surveys changes the database (new tables and columns, applied by the backend when it
starts). Before it, copy the database once by hand, besides the copy the update script takes:

```bash
cp ./data/survey.db ./data/survey.db.before-pictures
```

Pictures are stored in the database, so it grows with them (uploads are shrunk to 1600 px and stored as WebP,
usually 100-300 KB each).

**Upload limit in the reverse proxy.** A photo can be up to 15 MB, so a request up to 16 MB must get through. The
frontend container allows it already. In DSM, check the entry from "HTTPS at home" (**Control Panel → Login Portal →
Advanced → Reverse Proxy → Edit**): it should not carry a body size limit below 16 MB (no custom header or
nginx setting that limits it). Test it by choosing a photo of 10 MB or more at `https://umfragen.local.<domain>`:
if it fails with "too big" although the photo is under 15 MB, something in front of the app cuts it off. Any other
proxy in the way (for example the one of the tunnel) needs the same.

**Reaching the internet.** Only "Get from link" in a picture slot needs the backend container to reach the internet
(it fetches the picture from the address). Check it from the NAS:

```bash
docker exec <backend-container> python -c "import urllib.request; urllib.request.urlopen('https://example.org', timeout=5)"
```

No output means it works; a traceback means the container has no outside access (a firewall rule, or a Docker network
without a route). Choosing a file, pasting a picture and "From my pictures" work without it.

### Rolling back an update

If a new version misbehaves, go back to the previous one. First **disable the scheduled task**, otherwise the next
night installs the same version again. Then, in the app folder:

```bash
cd /volume1/docker/survey
# 1. Point latest at the previous images (frontend only if it was updated; see logs/update.log)
sudo docker tag ghcr.io/frankandreas/family-survey-backend:previous ghcr.io/frankandreas/family-survey-backend:latest
sudo docker tag ghcr.io/frankandreas/family-survey-frontend:previous ghcr.io/frankandreas/family-survey-frontend:latest

# 2. Restore the database from the backup taken right before the update
#    (the new version may have changed it). Changes made since the update are lost.
sudo docker stop survey-backend
sudo sh -c 'gunzip -c db-backups/survey-YYYYMMDD-HHMMSS.sqlite.gz > data/survey.db'

# 3. Start the previous version
sudo docker-compose up -d backend frontend
```

Re-enable the task once a fixed version is published.

## Trying the Go backend

A drop-in replacement of the backend, written in Go, is on trial: same API, same database, same settings, a fraction
of the memory (image `ghcr.io/frankandreas/family-survey-backend-go`). Switching is two lines of `compose.yaml`, both
marked `# Python` in the backend service; the replacements are in the comment above them.

**Measure first**, with the Python backend after a day of normal use (`VmRSS` + `VmSwap` of the container's main
process, so memory pushed out to swap still counts; `docker stats` as well). `scripts/measure-memory.sh` reads them
and splits `VmRSS` into `RssAnon` and `RssFile`: compare `RssAnon + VmSwap`, the memory that competes for RAM and
swap (`RssFile` is shared libraries, which the kernel drops and reads again). Copy it to the app folder (on the NAS it
needs sudo to find the container's process):

```bash
sudo ./measure-memory.sh survey-backend
sudo docker stats --no-stream survey-backend
```

**Switch to Go:** back up the database (`cp ./data/survey.db ./data/survey.db.before-go`), then in `compose.yaml`

```yaml
    image: ghcr.io/frankandreas/family-survey-backend-go:latest
      test: [ "CMD", "survey", "healthcheck" ]
```

and `sudo docker-compose up -d backend`. `GOMEMLIMIT=64MiB` (already in the environment) is the Go backend's soft
memory cap. After a day, measure again the same way.

**Switch back:** the two lines as they were (the image `ghcr.io/frankandreas/family-survey-backend:latest` and the
`python3 …` healthcheck) and `sudo docker-compose up -d backend`. Both read and write the same database, so
nothing is lost either way.

During the trial:

- The Go backend starts only on a database at the current version (Alembic `0005`, which the Python backend of
  today leaves) or an empty one; it never changes the database's layout. A database at any other version is refused
  at start (the log says which), so switch back to Python and let it update the database first.
- Pictures uploaded under Python and uploaded again under Go are stored a second time (Go's WebP bytes differ), a
  one-off duplicate in "My pictures".
- The update script backs up the database with either image (the Go one has `survey backup -` instead of Python);
  copy the new `nas-update.sh` to the app folder before switching.
- `docker compose up --build` builds `./backend` (the Python one) whatever the image line says; use the published
  images.
- The check under "Reaching the internet" runs Python, which the Go image doesn't have: run it before switching.
