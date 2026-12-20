# PlayStation Manager

PlayStation Manager (`ps3mgr`) manages PS2 games through Open PS2 Loader USB storage or PS4 fake-PKG conversion, PS3 games through FTP, PS4 packages through flatZ Remote Package Installer, and PS5 games through etaHEN Direct Package Installer v2 or ShadowMountPlus FTP. Every platform has isolated library, device, event, and queue state, so work on one platform never blocks another platform.

It replaces the external `bash`, `nmap`, `timeout`, and `lftp` dependencies used by `ps3-games.sh`. The executable contains its FTP client, network scanner, HTTP API, SSE event stream, and web interface.

## Build and run

Go 1.23 or newer is required.

```sh
go build -o ps3mgr ./cmd/ps3mgr

export PS3MGR_PS3_GAME_DIR=/data/games
export PS3MGR_PS2_GAME_DIR=/data/ps2
export PS3MGR_PS2_SYSTEM_DIR=/data/ps2/system
export PS3MGR_PS2_USB_MOUNT_ROOT=/mnt/usb
export PS3MGR_PS2_COVER_DOWNLOAD=true
export PS3MGR_PS2_FPKG_EMULATOR=/data/JakV2.pkg
export PS3MGR_PS4_GAME_DIR=/data/ps4
export PS3MGR_PS4_RPI_PORT=12800
export PS3MGR_PS4_PKG_LISTEN=0.0.0.0:8081
export PS3MGR_PS4_ADVERTISE_URL=http://192.168.1.20:8081
export PS3MGR_PS5_GAME_DIR=/data/ps5
export PS3MGR_PS5_REMOTE_GAME_DIR=/data/etaHEN/games
export PS3MGR_PS5_FTP_PORT=2121
./ps3mgr serve
```

Open `http://127.0.0.1:8080`. The server binds to localhost by default so it is not accidentally exposed to the LAN. `GET /api/health` is a lightweight liveness check; `GET /api/ready` validates the configured library directories and reports optional PS2 USB/system, cover-cache, and PS4 package-server warnings. Readiness returns HTTP 503 when a required library is inaccessible.

Platform pages have stable, refresh-safe paths: `/ps2-games`, `/ps2-usb`, `/ps2-queue`, `/ps3-games`, `/ps3-consoles`, `/ps3-scan`, `/ps3-queue`, `/ps4-games`, `/ps4-consoles`, `/ps4-scan`, `/ps4-queue`, `/ps5-games`, `/ps5-consoles`, `/ps5-scan`, and `/ps5-queue` (with `/dashboard` for the overview).

## Docker

Build and run the image locally:

```sh
docker build \
  --build-arg VERSION=dev \
  -t ps3mgr:dev .

docker run --rm \
  -p 8080:8080 \
  -p 8081:8081 \
  -e PS3MGR_PS4_RPI_PORT=12800 \
  -e PS3MGR_PS4_ADVERTISE_URL=http://192.168.1.20:8081 \
  -v /data/games:/games:ro \
	-v /data/ps2:/data/ps2 \
	-v /data/ps4:/data/ps4:ro \
	-v /data/ps4-covers:/data/ps4/covers \
	-v /data/ps5:/data/ps5 \
	-v /media/ps2-usb:/mnt/usb \
  ps3mgr:dev
```

The USB bind mount supports both common layouts. A USB can be bound directly (`-v /media/usb0:/mnt/usb`) and appears as `usb-root`, or a parent can contain several targets (`/mnt/usb/usb0`, `/mnt/usb/usb1`). Standard OPL folders such as `DVD`, `ART`, and `CFG` are never mistaken for devices. The application does not mount devices, access `/dev/sdX`, or require privileged mode. It only writes to discovered targets inside `PS3MGR_PS2_USB_MOUNT_ROOT`; ensure the container user can read and write those host mounts. The PS2 library or at least its `covers` subdirectory must be writable for cover caching. To keep ISOs read-only, bind `/data/ps2` read-only and add a second writable bind at `/data/ps2/covers`.

The `/ps2-usb` page reports the mounted filesystem and FAT32 compatibility as `COMPATIBLE`, `INCOMPATIBLE`, or `UNKNOWN`. Linux detects FAT-family, exFAT, ext, XFS, Btrfs, tmpfs, and FUSE-backed mounts through filesystem metadata. A Docker bind mount cannot expose the MBR partition table and FAT metadata does not reliably distinguish FAT16 from FAT32, so verify ambiguous targets on the host. Formatting and partitioning remain host responsibilities.

`Initialize OPL Layout` is Docker-safe: it accepts a discovered USB target ID, creates the OPL directories, and copies `PS3MGR_PS2_SYSTEM_DIR` into that mounted target. It never formats, partitions, mounts, or unmounts a device.

If `/ps2-usb` shows no target, inspect `GET /api/ps2/usb/status`. It reports the exact configured root, discovery mode, and inaccessible/skipped paths. After changing a Docker bind mount, recreate the container—Docker cannot add a new host bind mount to an already-created container. A direct bind to `/mnt/usb` appears as `usb-root`; a parent layout exposes child IDs such as `usb0`.

The container listens on `0.0.0.0:8080` for the panel and `0.0.0.0:8081` for PS4 PKG downloads. `PS3MGR_PS4_ADVERTISE_URL` is intentionally not given a Docker default because it must contain this host's real LAN IP, not `0.0.0.0`, `localhost`, or the container IP.

Port `8081` is a dedicated PS4 package server, not a second copy of the panel. Its root, `http://HOST_LAN_IP:8081/`, indexes `.pkg` files recursively below `PS3MGR_PS4_GAME_DIR` and provides range-capable links. `http://HOST_LAN_IP:8081/healthz` returns a small JSON health response. Non-PKG files, paths outside the library, and symlink escapes are never served. Queue installs still use temporary unguessable URLs. The listener starts even when `PS3MGR_PS4_ADVERTISE_URL` is missing, but package installation remains disabled until that variable contains an address reachable from the PS4. Docker users must publish both `-p 8080:8080` and `-p 8081:8081` and recreate the container after changing either the environment or published ports.

On Linux, host networking can make local PS3 discovery more predictable:

```sh
docker run --rm \
  --network host \
  -v /data/games:/games:ro \
	-v /data/ps2:/data/ps2:ro \
	-v /data/ps2-covers:/data/ps2/covers \
	-v /data/ps4:/data/ps4:ro \
	-v /data/ps4-covers:/data/ps4/covers \
	-v /data/ps5:/data/ps5 \
	-v /media/ps2-usb:/mnt/usb \
  ghcr.io/OWNER/ps3mgr:latest
```

Replace `OWNER` with the lowercase GitHub account or organization name.

PS5 folder conversion and console pulls require a writable PS5 mount. Give container UID `65532` write access to `/data/ps5` and the directories where images are created. For browsing or uploading existing PS5 games, the library can be mounted read-only.

## Automated releases and GHCR

The GitHub Actions workflow performs formatting, vet, race tests, and builds before publishing anything.

- Every pushed commit publishes a multi-architecture image as `ghcr.io/OWNER/REPOSITORY:sha-<full-commit-sha>`.
- A push to the repository's default branch also updates `:latest`.
- A tag such as `v1.2.3` publishes container tags `1.2.3`, `1.2`, and `1`, then creates the corresponding GitHub Release.
- Version tags containing a suffix, such as `v1.2.3-rc.1`, create a prerelease and do not replace the latest stable GitHub Release.
- Release assets cover Linux, macOS, and Windows on amd64 and arm64, accompanied by `checksums.txt`.

Create a release by pushing a semantic version tag:

```sh
git tag v1.0.0
git push origin v1.0.0
```

GHCR publishing uses the workflow's built-in `GITHUB_TOKEN`; no registry password secret is required. Repository Actions must be allowed to write packages.

For development:

```sh
go fmt ./...
go vet ./...
go test ./...
go build ./...
```

## Local library layout

Each immediate child directory of `PS3MGR_PS3_GAME_DIR` is treated as one game:

```text
/data/games/
├── Battlefield 3/
│   └── PS3_GAME/
│       ├── PARAM.SFO
│       └── ICON0.PNG
├── Dead Space 3/
└── PES 2013/
```

When available, `PS3_GAME/PARAM.SFO` supplies the title, title ID, version, and inferred region, while `ICON0.PNG` supplies the cover. A malformed or incomplete game directory remains visible using its directory name and the built-in placeholder.

### Offline PS2 covers

PS2 covers are cached local files. When a scanned game has a known serial and no matching local cover, the server downloads its default cover from [xlenore/ps2-covers](https://github.com/xlenore/ps2-covers) and writes it beneath the `covers` directory at the root of `PS3MGR_PS2_GAME_DIR`:

```text
/data/ps2/
├── Gran Turismo 4.iso
├── God of War.iso
└── covers/
    ├── SCES-51719.jpg
    ├── default/
    │   └── SCUS-97399.jpg
    └── 3d/
        └── SCUS-97399.png
```

The downloaded cache uses `covers/<SERIAL>.jpg`. Existing files always take priority and cause no network request. The `default/<SERIAL>.jpg` and `3d/<SERIAL>.png` layouts remain compatible with manually copied repository files. JPG, JPEG, PNG, and WebP are supported, with case-insensitive extensions and serial separators. Existing same-name images beside an ISO have highest priority.

Only current games with known serials are requested. Downloads are bounded, validated as JPEG/PNG, and committed atomically; failures leave the game visible with its built-in placeholder. Set `PS3MGR_PS2_COVER_DOWNLOAD=false` to prohibit new downloads and use cached/manual images only. Once cached, covers work without internet access. The browser never receives a remote image URL: the embedded UI serves CSS, JavaScript, covers, and API calls from the application origin under a same-origin content security policy.

The cache path is derived from the path inside the container. If the host library is `/srv/games/ps2` and it is mounted at `/library/ps2`, configure both values consistently:

```text
-v /srv/games/ps2:/library/ps2
-e PS3MGR_PS2_GAME_DIR=/library/ps2
```

The container runs as non-root UID `65532`, so that bind mount must permit UID `65532` to create and write `/library/ps2/covers`. The PS2 Games page reports the resolved container cache path and any permission error.

## Commands

```text
ps3mgr --help
ps3mgr ps2 --help
ps3mgr ps2 local-games [--dir /data/ps2] [--size] [--json]
ps3mgr ps2 games [--dir /data/ps2] [--json]
ps3mgr ps2 usb [--json]
ps3mgr ps2 compare --usb usb0 [--json]
ps3mgr ps2 install --usb usb0 "God of War" "Gran Turismo 4"
ps3mgr ps2 install --usb usb0 --all
ps3mgr ps2 queue [--json]
ps3mgr ps2 fpkg-status [--json]
ps3mgr ps2 fpkg "God of War"
ps3mgr ps2 fpkg --all
ps3mgr ps4 --help
ps3mgr ps4 local-games [--dir /data/ps4] [--json]
ps3mgr ps4 scan 192.168.1.0/24 [--workers 32] [--json]
ps3mgr ps4 add-console --ip 192.168.1.154 [--json]
ps3mgr ps4 compare --ip 192.168.1.154 [--dir /data/ps4] [--json]
ps3mgr ps4 install --ip 192.168.1.154 "CUSA12345"
ps3mgr ps4 pull --ip 192.168.1.154 "Game title or ID"
ps3mgr ps4 install --ip 192.168.1.154 --all
ps3mgr ps4 queue [--json]
ps3mgr ps5 --help
ps3mgr ps5 local-games [--dir /data/ps5] [--json]
ps3mgr ps5 scan 192.168.1.0/24 [--workers 32] [--json]
ps3mgr ps5 add-console --ip 192.168.1.155 [--json]
ps3mgr ps5 games --ip 192.168.1.155 [--json]
ps3mgr ps5 compare --ip 192.168.1.155 [--dir /data/ps5] [--json]
ps3mgr ps5 install --ip 192.168.1.155 "PPSA01325"
ps3mgr ps5 install --ip 192.168.1.155 --all
ps3mgr ps5 queue [--json]
ps3mgr local-games [--dir /data/games] [--json]
ps3mgr scan 192.168.1.0/24 [--workers 32] [--json]
ps3mgr consoles [--json]
ps3mgr add-console --ip 192.168.1.152 [--json]
ps3mgr games --ip 192.168.1.152 [--remote-dir /dev_hdd0/GAMES] [--json]
ps3mgr compare --ip 192.168.1.152 [--dir /data/games] [--json]
ps3mgr install --ip 192.168.1.152 "PES 2013" "Dead Space 3"
ps3mgr install --ip 192.168.1.152 --stop-on-error "PES 2013"
ps3mgr serve [--listen 127.0.0.1:8080] [--dir /data/games]
```

Game arguments accepted by `install` can be an exact title, title ID, or the stable ID shown by `local-games --json`. Flags take precedence over environment defaults.

`consoles` reports in-memory discoveries from the running application. The web panel maintains this state for its lifetime; no database or configuration file is created.

## Environment variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `PS3MGR_PS3_GAME_DIR` | `.` | Local directory containing PS3 game folders |
| `PS3MGR_PS2_GAME_DIR` | `./ps2-games` | Recursive local PS2 ISO library |
| `PS3MGR_PS2_SYSTEM_DIR` | `./ps2-system` | Required OPL/system files copied to a selected USB target |
| `PS3MGR_PS2_USB_MOUNT_ROOT` | `/mnt/usb` | Parent containing discovered mounted USB directories |
| `PS3MGR_PS2_COVER_DOWNLOAD` | `true` | Download only missing known-serial covers and cache them locally |
| `PS3MGR_PS2_FPKG_EMULATOR` | `./PS22PS4-GUI/bin/emulators/JakV2.pkg` (`/data/JakV2.pkg` in Docker) | User-supplied PS2 Classics emulator fake PKG used as the conversion template |
| `PS3MGR_PS4_GAME_DIR` | `./ps4-games` | Recursive local PS4 `.pkg` library |
| `PS3MGR_PS4_REMOTE_GAME_DIR` | `/user/app` | Installed game directory for `ps4 pull`. The default uses RPI over HTTP. Custom directories use FTP. |
| `PS3MGR_PS4_RPI_PORT` | `12800` | Console port used for the RPI API and HTTP package pulls |
| `PS3MGR_PS4_PKG_LISTEN` | `0.0.0.0:8081` | Local HTTP listener used to stream PKGs to the PS4 |
| `PS3MGR_PS4_ADVERTISE_URL` | empty | Required for installs; HTTP URL with the manager host's LAN IP and package port |
| `PS3MGR_PS4_RPI_TIMEOUT` | `15s` | Timeout for Remote Package Installer API calls |
| `PS3MGR_PS5_GAME_DIR` | `./ps5-games` | Local PS5 package, folder and image library |
| `PS3MGR_PS5_REMOTE_GAME_DIR` | `/data/etaHEN/games` | PS5 FTP installation/library directory |
| `PS3MGR_PS5_FTP_PORT` | `2121` | etaHEN FTP port used for PS5 scan and transfers |
| `PS3MGR_PS5_FTP_USER` | `anonymous` | PS5 FTP username |
| `PS3MGR_PS5_FTP_PASSWORD` | empty | PS5 FTP password |
| `PS3MGR_REMOTE_GAME_DIR` | `/dev_hdd0/GAMES` | PS3 destination/library directory |
| `PS3MGR_LISTEN` | `127.0.0.1:8080` | Web listen address |
| `PS3_FTP_USER` | `anonymous` | FTP username |
| `PS3_FTP_PASSWORD` | empty | FTP password |
| `PS3MGR_WORKERS` | based on CPU, maximum 32 | Concurrent network scan workers |
| `PS3MGR_SCAN_TIMEOUT` | `500ms` | Fast TCP probe timeout for each address |
| `PS3MGR_FTP_TIMEOUT` | `8s` | FTP operation and connection timeout |

Durations use Go syntax such as `500ms`, `8s`, or `2m`.

`serve` writes structured text logs suitable for Docker collection. Startup logs show configured library/USB paths, separate PS2–PS5 counts, discovered USB capacity, FTP/API ports, PS4 advertised package URL, and stable section URLs. Runtime logs cover console discovery and each platform's queue lifecycle with `[PS2]`, `[PS3]`, `[PS4]`, or `[PS5]` messages. Credentials and tokenized package URLs are never logged, and high-frequency progress stays on the event stream instead of flooding stdout.

## PS4 / Remote Package Installer behavior

Install and run [flatZ Remote Package Installer](https://github.com/flatz/ps4_remote_pkg_installer) on the PS4. Keep that application open and in focus while the manager sends the initial command; after the task is prepared, it may be minimized. The manager scans port 12800 and verifies the RPI API rather than accepting any open HTTP port.

The local scanner accepts `.pkg` case-insensitively, validates the PS4 PKG magic, reads content/title IDs, classifies game, patch, DLC, and license content, and groups numbered multipart files. Multipart URLs are sent in consecutive order as required by RPI. Invalid files merely renamed to `.pkg` are ignored.

### How a package's kind is decided

Packages rebuilt outside Sony's tooling routinely carry a content type that does not match what the file holds, so two further signals override the header.

A file name that spells out its kind as a whole word wins over the header: `base` or `basegame` makes it a base game, `patch` or `update` a patch, and `dlc`, `addon`, or `addcont` a DLC. Case is ignored, trailing digits belong to the word so `dlc01` still reads as DLC, and a word must be bounded by a separator or the ends of the name — `Baseball`, `Database`, and `Basecamp` are not matched. A name that says both `base` and `patch` is read as the base download of a patched release.

A title then keeps a single base game. A repack that merges a game with its updates is built as a full game package too, so several files under one CUSA can claim to be the base; the one whose name says `base` wins, and failing that the lowest application version does, because a base application is always the earliest version of its title. The rest become patches of it. A title whose only game package is such a repack keeps it as the base, so it stays installable on its own. Both `V0100` and `v1.00` spellings of the version are read, and an unversioned name counts as the earliest.

```text
Minecraft.PlayStation4.Edition_CUSA00265_v1.00_[1.70]_….pkg   → base game
Minecraft_CUSA00265_v3.43_BACKPORT_[505-672-7xx-…]_….pkg      → patch
```

Reclassification only changes a package's badge and its position in the queue. Selecting a patch-classified repack on its own still queues and installs it.

### Title groups in the PS4 Packages page

A patch or DLC carries its base game's title ID, so the PS4 Packages page shows one card per CUSA instead of one card per file. The card carries the title's cover, combined size, and a badge per content kind (`BASE`, `PATCH v1.09`, `DLC ×3`, `LIC`); clicking it selects or deselects the whole title, and expanding it lists the individual packages with their own checkboxes so a single patch or DLC can be queued on its own. A partly selected title is marked with a dash instead of a check. A PKG without a title ID cannot be attributed to a game and stands alone.

Whatever the selection, a submitted batch is ordered base → patch → DLC → license per title, because RPI rejects a patch or DLC whose base title is not yet installed. A base game recognized from its file name leads the whole batch, ahead of every other title. Each package remains its own queue job.

Install state is reported per title, not per file: RPI's `is_exists` answers whether a CUSA is present on the console and cannot prove that a particular patch or DLC was applied. The card's status badge and the `Installed title` / `Missing title` filters therefore describe the title, individual patch and DLC rows show `—` unless they are in the queue, and `Select missing` picks every package of every title the console does not have.

### Offline PS4 covers

PS4 cover handling is entirely local. During a scan, the manager reads the PKG file table and extracts its embedded `icon0` into `covers/<CUSA>.png` below `PS3MGR_PS4_GAME_DIR`. Existing cached images are reused without reopening the icon payload. A manually supplied image beside the first PKG part, or `covers/CUSAxxxxx.jpg`, `.jpeg`, `.png`, or `.webp`, takes priority over extraction.

The browser receives only `/api/ps4/games/{id}/cover`; it never receives an external image URL. The PS4 Games page reports the resolved container cache path, cached-image count, and bind-mount permission errors. To keep PKGs read-only in Docker, mount a separate writable host directory over the cache:

```text
-v /data/ps4:/data/ps4:ro
-v /data/ps4-covers:/data/ps4/covers
```

The writable cache directory must be accessible to the image's non-root UID `65532`.

PS4 installation does not upload the package to the console. The manager starts a concurrent HTTP range server, creates an unguessable temporary URL for each selected part, and tells RPI to download those URLs. URLs are revoked after completion or failure and can only resolve files inside `PS3MGR_PS4_GAME_DIR`. The PS4 queue processes one package group at a time and runs independently from the PS2, PS3, and PS5 workers.

The console must be running a Remote Package Installer. flatZ's original build and PS4RPI listen on `12800`. Some other ports use `12801`. Set `PS3MGR_PS4_RPI_PORT` to match. Detection probes the installer API itself rather than trusting an open port, so a wrong port is reported as "not a PS4 Remote Package Installer" rather than failing later during an install. Only one installer may run on the console at a time; a second one fails to bind and the console must be restarted.

A running install can be paused and resumed per job from `/ps4-queue`. The task keeps its registration and the bytes already transferred on the console, so a resume continues the download instead of restarting it. This is separate from the queue-wide pause, which only holds back jobs that have not started yet. An install task also outlives the manager process: when a job starts, the console is asked whether it already holds a task for that content ID, and an existing one is adopted, preserving its progress instead of colliding with it.

`PS3MGR_PS4_PKG_LISTEN` is where the manager binds locally. `PS3MGR_PS4_ADVERTISE_URL` is the address sent to the PS4. For example, with a manager host at `192.168.1.20`, use `0.0.0.0:8081` for the listener and `http://192.168.1.20:8081` for the advertised URL. Allow TCP 8081 through the host firewall and publish that port from Docker. No external CDN, JavaScript, CSS, or image resource is used by the web panel.

For the standard `/user/app` library, PS4 pulls use RPI's HTTP server on
the configured RPI port (12800 by default). RPI 1.20 discovers installed CUSA
games automatically. An existing `/data/rpi-downloads.txt` restricts the catalog
to the title IDs listed in the file. HTTP pulls copy the base game, patches, and DLC. An
interrupted package gets up to two automatic retries and resumes from the
partial file while the source ETag matches. When you retry the whole pull,
completed HTTP packages with a matching local file, source ETag, and size
are reused. Older downloads without a completion record are downloaded once
before they can be reused.
If the HTTP catalog is unavailable, the manager reports the HTTP error. A
custom FTP game directory continues to use FTP.

Each selected `app.pkg` is copied directly into the local PS4 library as `<title> - <CUSA>.pkg`, without a containing game directory. Update packages found below `/user/patch/<CUSA>` are saved beside it as `<title> - <CUSA>.patch.pkg`, followed by `.patch01.pkg`, `.patch02.pkg`, and so on when more than one update PKG exists. DLC packages found at `/user/addcont/<CUSA>/*/ac.pkg` are saved as `<title> - <CUSA>.DLC.pkg`, then `.DLC01.pkg`, `.DLC02.pkg`, and so on.

## PS2 / Open PS2 Loader behavior

The PS2 scanner accepts `.iso` case-insensitively and reads `SYSTEM.CNF` directly from ISO9660 images to identify serials including `SLUS`, `SLES`, `SCUS`, `SCES`, `SLPM`, `SLPS`, and related legitimate prefixes. Filename detection is a fallback; an unidentified ISO remains visible as `unknown` but cannot be installed until it has a reliable game ID.

## PS2 to PS4 fake-PKG conversion

The converter follows the open-source [Nazky/PS22PS4-GUI](https://github.com/Nazky/PS22PS4-GUI) template method, but performs every step natively in Go. There is no `orbis-pub-cmd`, `gengp4`, or `magick` executable, no GP4 intermediate file, and no Wine: `internal/orbis` implements the PS4 PKG and PFS formats directly, including AES-XTS encryption, HMAC block signing, PFSC containers, `param.sfo` parsing, and the artwork scaler.

A conversion reads the user-supplied PS2 Classics emulator FPKG with the all-zero passcode, extracts its filesystem, streams the selected ISO in as `image/disc01.iso`, patches `CONTENT_ID`, `TITLE_ID`, `TITLE`, and the emulator configuration, renders the artwork, writes the finished package, and verifies the PS4 PKG magic before publishing it into `PS3MGR_PS4_GAME_DIR`. The ISO is never copied into a staging directory, so a conversion needs room for the output package only. Conversion jobs have their own cancellable queue on `/ps2-queue`; completed output becomes visible in the PS4 package library and can then be installed through Remote Package Installer.

The repository does not redistribute an emulator package. Supply a template you are entitled to use, and point `PS3MGR_PS2_FPKG_EMULATOR` at it. In the container the default location is `/data/JakV2.pkg`:

```text
-v /data:/data
/data/JakV2.pkg
```

The PS4 library must be writable while building—do not use the read-only `/data/ps4` bind shown for install-only deployments.

Optional per-game files are loaded only from `PS3MGR_PS2_SYSTEM_DIR/fpkg`, keyed by the normalized serial:

```text
ps2-system/fpkg/
├── configs/SCUS-97399.txt
├── lua/SCUS-97399_config.lua
└── backgrounds/SCUS-97399.png
```

Per-game files may be named with either spelling of the serial (`SCUS-97399` or `SCUS97399`).

The cached/local PS2 cover becomes the 512×512 PS4 icon and 228×128 save icon; images are decoded, rescaled, and re-encoded as PNG in-process. A configured background becomes `pic1.png` at 1920×1080. Games without a cover retain the emulator template artwork. Titles must fit the template's `TITLE` field (128 bytes in the stock template), and games with unknown serials are rejected before conversion.

For FAT32-compatible images, the installer writes OPL's `DVD/<SERIAL>.<title>.iso` layout. Images above the FAT32 single-file limit use the official USBExtreme layout: 1 GiB `ul.<crc>.<serial>.<part>` files plus fixed 64-byte records in the root `ul.cfg`. Existing unrelated `ul.cfg` records are preserved. Writes use `.partial` files, support cancellation, and are verified before completion.

The configured PS2 system directory must exist and contain files before installation. The installer prepares standard OPL directories (`DVD`, `CD`, `ART`, `CFG`, `VMC`, `THM`, and `APPS`) and copies the configured system tree into the USB target's `system` directory without invoking Bash, `cp`, `df`, `iso2opl`, or another shell utility.

## PS5 packages and ShadowMountPlus games

The PS5 module follows the [ShadowMountPlus layout](https://github.com/drakmor/ShadowMountPlus): games are discovered below a dedicated local root and uploaded to `/data/etaHEN/games` by default. It recognizes direct game folders containing `sce_sys/param.json` and every documented image source: `.ffpkg`, `.exfat`, `.ffpfs`, and `.ffpfsc`. Folder metadata supplies the title ID, localized title, and local icon where available; PPSA and CUSA IDs are also detected in filenames. Normal game discovery skips `backports/`.

**Install a PS5 A53 FPKG.** Place the existing `.pkg` file under `PS3MGR_PS5_GAME_DIR`. On a PS5 with compatible package support, enable **Direct Package Installer v2** in etaHEN Toolbox. Select the package on **PS5 Games** and click **Install selected**, or run `ps3mgr ps5 install --ip 192.168.1.155 "Game.pkg"`. The PS5 queue streams the package to port 12800 and completes when etaHEN accepts the installation task. The console tracks the remaining installation. The library and FPKGi feed use the title ID, localized name and version from the embedded `param.json` when available. [etaHEN installer](https://github.com/etaHEN/etaHEN/blob/main/Source%20Code/util/source/DirectPKGInstaller.cpp)

**PS5 Games** groups files by title ID. Entries without an ID group by matching title, ignoring case. Use the card’s format picker to choose one file for installation or select **Folder** for conversion. **Select all** selects one file per visible card. Cards are usable while artwork loads. The page shows the server’s last scan when available and refreshes the list in the background.

Local PS5 cards read the title, title ID, version, region and logo directly from `sce_sys/param.json` and `sce_sys/icon0.png` inside raw `.exfat`, UFS2 `.ffpkg`, unsigned MkPFS `.ffpfs` and compressed `.ffpfsc` images. The reader supports both direct PFS game files and wrapped exFAT volumes. You can rename the image or remove the original folder. No mount, extraction or separate artwork file is required. If embedded data is missing or unreadable, the card falls back to the filename and any matching PNG or JPEG beside the image.

PS5 pulls keep the original filename and extension for packages and ShadowMountPlus images. The library shows a matching PNG or JPEG beside the file, or the embedded icon in a native `.pkg`. When available, a pull also saves artwork from the console beside the downloaded game. For `.ffpfsc` containers, it can read the avatar from the nested image mounted by ShadowMountPlus. The container can still be copied while unmounted.

Network discovery probes port 2121 and verifies both `/data` and `/data/etaHEN` markers before registering a host as a PS5. The web API accepts a console ID and local game IDs, never an arbitrary remote filesystem path. PS5 transfers are sequential within their own queue, but run concurrently with PS2 and PS3 jobs.

### Convert a PS5 folder to an image

On **PS5 Games**, select one or more local game folders, choose **exFAT**, **FFPKG** (UFS2), or **FFPFSC** (compressed exFAT), then click **Queue conversions**. The server checks that the selected builder is available and the output directories are writable before accepting the batch. It builds one image at a time and continues when you close the browser. Open **PS5 Queue** to see the current phase and elapsed time, check results, cancel a job, or retry it. Each completed image is available in the format picker on its game card.

The server saves conversion jobs in `.ps3mgr-conversion-queue.json` at the root of the PS5 library. Waiting jobs carry over across server or container restarts, including queues paused by the user. An interrupted build can be retried from **PS5 Queue** once its builder exits. The server removes partial staging files after it obtains the conversion lock. If a conversion from an older version left a staging directory named `.ps5-<hash>-<format>`, remove that directory only after confirming its builder has exited.

The CLI runs its own queue and waits for all selected folders to finish. Supply titles, title IDs, or the `library_id` values from `ps3mgr ps5 local-games --json`.

```sh
ps3mgr ps5 convert --format exfat PPSA12345 PPSA67890
ps3mgr ps5 convert --format ffpkg PPSA12345
ps3mgr ps5 convert --format ffpfsc PPSA12345
```

For queued API requests, send `{"game_ids":["LIBRARY_ID"],"format":"exfat"}` to `POST /api/ps5/convert`. The response is HTTP 202 with the queued jobs. Read their states and output filenames from `GET /api/ps5/queue`. The existing single-folder `game_id` request still returns the filename when the build finishes.

The Docker image includes the builders. For a standalone installation, place [MkPFS 1.1.0](https://github.com/PSBrew/MkPFS) on `PATH` for exFAT and FFPFSC. For FFPKG, install the BSD `makefs` utility or the [UFS2Tool CLI](https://github.com/SvenGDK/UFS2Tool). Conversion writes ordinary image files as the current user.

## FPKGi content lists

ps3mgr can publish its PS4 and PS5 libraries as [FPKGi](https://github.com/ItsJokerZz/FPKGi) content JSON, so FPKGi on a PS4 or PS5 can browse and download packages straight from this machine. Every entry is keyed by a direct download URL on the PS4 package server (port `8081`), so `PS3MGR_PS4_ADVERTISE_URL` must be set to an address the console can reach; without it the lists return HTTP 503.

Live lists, served by the package server for FPKGi's `CONTENT_URLS` (rescanned on every request):

| FPKGi category | URL |
| --- | --- |
| `games` | `http://HOST_LAN_IP:8081/fpkgi/ps4/games.json` |
| `updates` | `http://HOST_LAN_IP:8081/fpkgi/ps4/updates.json` |
| `DLC` | `http://HOST_LAN_IP:8081/fpkgi/ps4/dlc.json` |
| `PS5` | `http://HOST_LAN_IP:8081/fpkgi/ps5/ps5.json` |

For example, in `/user/data/FPKGi/config.json`:

```json
"CONTENT_URLS": {
  "games": "http://192.168.1.20:8081/fpkgi/ps4/games.json",
  "updates": "http://192.168.1.20:8081/fpkgi/ps4/updates.json",
  "DLC": "http://192.168.1.20:8081/fpkgi/ps4/dlc.json",
  "PS5": "http://192.168.1.20:8081/fpkgi/ps5/ps5.json"
}
```

The package server's index page (`http://HOST_LAN_IP:8081/`) links to these lists, and it also accepts `/ps4/fpkgi/games.json`, `/ps5/fpkgi` and the panel's paths (`/api/ps4/fpkgi/games.json`, `/api/ps5/fpkgi`) as aliases. Any other unknown path returns a 404 listing the correct URLs. The same files can be downloaded from the panel (the **Export FPKGi content JSON** panel on the dashboard, which also shows the live URLs and copies a ready-made `CONTENT_URLS` block, links on the PS4 Packages and PS5 Games pages, or `GET /api/ps4/fpkgi/{category}` and `GET /api/ps5/fpkgi`) and copied to `/user/data/FPKGi/ContentJSONs/`; their URLs still point at the package server.

- **PS4:** packages are grouped as games, updates, or DLC using the same rules as the PS4 Packages page. License-only packages are omitted, and so are split packages (`_0.pkg`, `_1.pkg`, …) because FPKGi downloads a single file per entry. Region, version, and the cached `icon0` cover are included when known.
- **PS5:** FPKGi installs `.pkg` files only, so the PS5 list contains the `.pkg` files found below `PS3MGR_PS5_GAME_DIR`; ShadowMountPlus folders and images are not listed. Package metadata falls back to the file name and header when needed, and an image beside the package with the same base name (`Game.png`, `.jpg`, `.jpeg`) takes priority over the embedded package icon. Only `.pkg` and those image files inside the PS5 library are reachable under `/fpkgi/ps5/`.

## PS3 and network requirements

- Enable an FTP server on the PS3 (commonly through webMAN MOD, multiMAN, or another trusted homebrew environment).
- Ensure the computer and PS3 can reach one another on the local network and TCP port 21 is permitted.
- Use only a private/local IPv4 CIDR that you are authorized to administer. Public networks and ranges larger than `/16` are rejected.
- The detector confirms PS3 filesystem markers such as `/dev_hdd0` or `/dev_flash`; an arbitrary FTP server is not reported as a PS3.
- Configure credentials if the FTP server does not allow anonymous access.

The FTP client supports passive mode (EPSV with PASV fallback), binary transfers, directory creation, per-file retries, reconnection, `REST`-based resume where supported, and cancellation. A completed remote file is skipped during a resumed installation. Interrupted console downloads retain their incomplete `.part` files and automatically retry from the saved byte offset; servers without download-resume support safely restart only that file from zero. Pull queues report the current file, discovered remote size, bytes received, speed, percentage, and ETA in the web panel. When the FTP server implements `SIZE`, completed uploads and downloads are verified against the remote byte count before they are accepted. PS5 connections disable the ftpsrv SELF-to-ELF view so signed executables such as `eboot.bin` are resumed and verified using their raw stored size.

## PS3 transfer behavior

PS3 callers use the PS3 FTP queue and games transfer one at a time. PS2 uses a separate OPL/USB queue that can run concurrently. A failed or cancelled PS3 game does not stop later PS3 games by default; use `--stop-on-error` in the CLI or the corresponding API field to cancel the remainder of that submitted PS3 queue.

The web panel provides:

- searchable, sortable, filterable game cards and cover images;
- select all, select missing, and selection size totals;
- private CIDR discovery and console selection;
- direct PS3 IP addition when the address is already known;
- per-console game refresh that updates installed/missing status;
- installed/missing comparison using title ID first and normalized title second;
- live SSE progress, speed, ETA, current file, retry, cancellation, pause-after-current, and clear-completed controls;
- in-page completion/error toasts and optional browser notifications.

`Pause` prevents the next game from starting; it does not interrupt the active FTP upload. `Cancel` uses context cancellation for the active game. The queue then continues to the next game unless stop-on-error was requested.

## HTTP API

The embedded web UI uses the same public application services as the CLI:

```text
GET    /api/health
GET    /api/ps2/games
GET    /api/ps2/games/{id}/cover
GET    /api/ps2/usb
GET    /api/ps2/usb/status
POST   /api/ps2/usb/{id}/prepare
GET    /api/ps2/compare/{usb_id}
POST   /api/ps2/queue
GET    /api/ps2/queue
GET    /api/ps2/queue/{id}
POST   /api/ps2/queue/{id}/cancel
POST   /api/ps2/queue/{id}/retry
GET    /api/ps2/fpkg/status
POST   /api/ps2/fpkg/queue
GET    /api/ps2/fpkg/queue
GET    /api/ps2/fpkg/queue/{id}
POST   /api/ps2/fpkg/queue/{id}/cancel
POST   /api/ps2/fpkg/queue/{id}/retry
GET    /api/ps4/games
GET    /api/ps4/games/{id}/cover
GET    /api/ps4/covers/status
GET    /api/ps4/fpkgi/{games|updates|dlc|all}
POST   /api/ps4/scan
GET    /api/ps4/consoles
POST   /api/ps4/consoles
GET    /api/ps4/consoles/{id}
GET    /api/ps4/consoles/{id}/games
POST   /api/ps4/consoles/{id}/rescan
GET    /api/ps4/compare/{id}
GET    /api/ps4/content/status
POST   /api/ps4/queue
GET    /api/ps4/queue
GET    /api/ps4/queue/{id}
POST   /api/ps4/queue/{id}/cancel
POST   /api/ps4/queue/{id}/retry
POST   /api/ps4/queue/pause
POST   /api/ps4/queue/resume
DELETE /api/ps4/queue/completed
GET    /api/ps5/games
POST   /api/ps5/convert
GET    /api/ps5/games/{id}/icon
GET    /api/ps5/fpkgi
POST   /api/ps5/scan
GET    /api/ps5/consoles
POST   /api/ps5/consoles
GET    /api/ps5/consoles/{id}/games
POST   /api/ps5/consoles/{id}/rescan
GET    /api/ps5/compare/{id}
POST   /api/ps5/queue
GET    /api/ps5/queue
GET    /api/ps5/queue/{id}
POST   /api/ps5/queue/{id}/cancel
POST   /api/ps5/queue/{id}/retry
POST   /api/ps5/queue/pause
POST   /api/ps5/queue/resume
DELETE /api/ps5/queue/completed
GET    /api/local-games
GET    /api/local-games/{id}/icon
POST   /api/scan
GET    /api/consoles
POST   /api/consoles
GET    /api/consoles/{id}
GET    /api/consoles/{id}/games
POST   /api/consoles/{id}/rescan
GET    /api/compare/{id}
POST   /api/queue
GET    /api/queue
GET    /api/queue/{id}
POST   /api/queue/{id}/cancel
POST   /api/queue/{id}/retry
POST   /api/queue/pause
POST   /api/queue/resume
DELETE /api/queue/completed
GET    /api/events
```

Example scan request:

```sh
curl -X POST http://127.0.0.1:8080/api/scan \
  -H 'Content-Type: application/json' \
  -d '{"cidr":"192.168.1.0/24","workers":32}'
```

Connect a known PS3 directly:

```sh
curl -X POST http://127.0.0.1:8080/api/consoles \
  -H 'Content-Type: application/json' \
  -d '{"ip":"192.168.1.152"}'
```

Refresh its installed games and comparison:

```sh
curl -X POST http://127.0.0.1:8080/api/consoles/192.168.1.152/rescan
```

Example queue request:

```json
{
  "console_id": "192.168.1.152",
  "game_ids": ["BLES01717", "deadspace3"],
  "stop_on_error": false
}
```

Requests are size-limited and validated. The API does not accept arbitrary FTP commands or local filesystem paths.

## Troubleshooting

**The local library does not load**

Check that `PS3MGR_PS3_GAME_DIR` exists, is a directory, and is readable by the current user. Run `ps3mgr local-games` to see the contextual filesystem error directly.

**The scan finds nothing**

Confirm the CIDR from the computer's network settings, verify that FTP is enabled on the PS3, and try `ps3mgr games --ip <PS3-IP>` to test the known address directly. Discovery deliberately ignores generic FTP servers.

The default TCP probe timeout is `500ms`, independent of the longer FTP timeout. On unusually slow Wi-Fi, increase it with `PS3MGR_SCAN_TIMEOUT=1s`. If the address is already known, use **PS3 Consoles → Add PS3 by IP** instead of scanning.

**Login fails**

Set `PS3_FTP_USER` and `PS3_FTP_PASSWORD` to the credentials configured by the PS3 FTP server. Passwords are neither logged nor returned through the API.

**A large upload was interrupted**

Retry the queue item. Files already complete on the PS3 are skipped, and partial files resume when the FTP server supports `SIZE` and `REST`. If the server rejects resume, the affected file—not the whole game—is sent again.

**The browser cannot connect from another device**

The safe default is loopback-only. To intentionally allow LAN access, choose a specific LAN interface address, for example `--listen 192.168.1.20:8080`. Avoid `0.0.0.0` unless that exposure is intended and protected by the local firewall.

**Go reports `error obtaining VCS status` while building**

This can happen when the source directory contains an empty or damaged `.git` directory. Repair/remove that repository metadata, or build without embedding VCS information:

```sh
go build -buildvcs=false -o ps3mgr ./cmd/ps3mgr
```

## Project structure

```text
cmd/ps3mgr/          executable and signal handling
internal/app/        shared application orchestration
internal/cli/        command interface
internal/config/     environment defaults
internal/domain/     game, console, event, and transfer models
internal/events/     in-memory event bus
internal/ftp/        native FTP protocol and PS3 operations
internal/games/      filesystem library, SFO parser, matching
internal/scanner/    bounded private-CIDR scanner
internal/transfers/  sequential queue state machine
internal/web/        HTTP API, SSE, and embedded UI
```

Runtime state intentionally remains in memory. The local filesystem and PS3 are the sources of truth.
