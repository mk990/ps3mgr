package ps4

import (
	"context"
	"fmt"
	"net"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ps3mgr/internal/domain"
	ps3ftp "ps3mgr/internal/ftp"
	"ps3mgr/internal/games"
	"ps3mgr/internal/scanner"
	"ps3mgr/internal/transfers"
)

// Service owns PS4 library, Remote Package Installer console, content server,
// and queue state. It is independent from every FTP and OPL worker.
type Service struct {
	GameDir  string
	Library  Library
	RPI      *RPIClient
	FTP      *ps3ftp.Service
	httpPull *httpPull
	Pulls    *transfers.Manager
	Content  *ContentServer
	Scanner  *scanner.Scanner
	Queue    *Queue
	Covers   *CoverCache
	events   Publisher

	mu       sync.RWMutex
	local    []Package
	consoles map[string]domain.Console
}

type pullDownloader struct {
	ftp  *ps3ftp.Service
	http *httpPull
}

func (d pullDownloader) DownloadGame(ctx context.Context, ip string, game domain.Game, localRoot string, progress func(ps3ftp.Progress)) error {
	if d.http != nil && path.Clean(game.RemotePath) == path.Join("/user/app", game.ID) {
		catalog, err := d.http.catalog(ctx, ip)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		title, ok := catalog[game.ID]
		if !ok {
			return fmt.Errorf("game %s is missing from the PS4 HTTP catalog", game.ID)
		}
		return d.downloadSharedGame(ctx, ip, game, title, localRoot, progress)
	}
	baseName := ps4DownloadName(game)
	basePath := game.RemotePath
	if names, err := d.ftp.Names(ctx, ip, game.RemotePath); err == nil {
		basePath = ""
		for _, name := range names {
			if strings.EqualFold(name, "app.pkg") {
				basePath = path.Join(game.RemotePath, name)
				break
			}
			if basePath == "" && strings.EqualFold(path.Ext(name), ".pkg") {
				basePath = path.Join(game.RemotePath, name)
			}
		}
		if basePath == "" {
			return fmt.Errorf("installed PS4 game %s contains no app.pkg", game.ID)
		}
	}
	if err := d.ftp.DownloadFile(ctx, ip, basePath, filepath.Join(localRoot, baseName+".pkg"), progress); err != nil {
		return fmt.Errorf("download PS4 base game %s: %w", game.ID, err)
	}
	titleID := strings.ToUpper(titleIDPattern.FindString(game.ID))
	if titleID == "" {
		return nil
	}
	patchRoot := path.Join("/user/patch", titleID)
	patches, err := d.ftp.Names(ctx, ip, patchRoot)
	if err == nil {
		patches = orderedPKGNames(patches)
		for index, name := range patches {
			remotePath := path.Join(patchRoot, name)
			localPath := filepath.Join(localRoot, patchDownloadName(baseName, index))
			if err := d.ftp.DownloadFile(ctx, ip, remotePath, localPath, progress); err != nil {
				return fmt.Errorf("download PS4 update %s (%s): %w", titleID, name, err)
			}
		}
	}
	addcontRoot := path.Join("/user/addcont", titleID)
	contentDirs, err := d.ftp.Names(ctx, ip, addcontRoot)
	if err != nil {
		return nil
	}
	sort.Slice(contentDirs, func(i, j int) bool { return strings.ToLower(contentDirs[i]) < strings.ToLower(contentDirs[j]) })
	dlcIndex := 0
	for _, contentDir := range contentDirs {
		remoteDir := path.Join(addcontRoot, contentDir)
		files, listErr := d.ftp.Names(ctx, ip, remoteDir)
		if listErr != nil {
			continue
		}
		for _, name := range files {
			if !strings.EqualFold(name, "ac.pkg") {
				continue
			}
			remotePath := path.Join(remoteDir, name)
			localPath := filepath.Join(localRoot, dlcDownloadName(baseName, dlcIndex))
			if err := d.ftp.DownloadFile(ctx, ip, remotePath, localPath, progress); err != nil {
				return fmt.Errorf("download PS4 DLC %s (%s): %w", titleID, contentDir, err)
			}
			dlcIndex++
		}
	}
	return nil
}

func (d pullDownloader) downloadSharedGame(ctx context.Context, ip string, game domain.Game, title sharedTitle, localRoot string, progress func(ps3ftp.Progress)) error {
	baseName := ps4DownloadName(game)
	prefix := "/" + game.ID
	if err := d.http.download(ctx, ip, prefix, filepath.Join(localRoot, baseName+".pkg"), progress); err != nil {
		return err
	}
	for index, name := range title.patches {
		if err := d.http.download(ctx, ip, prefix+"/patch/"+name, filepath.Join(localRoot, patchDownloadName(baseName, index)), progress); err != nil {
			return err
		}
	}
	for index, name := range title.dlc {
		if err := d.http.download(ctx, ip, prefix+"/dlc/"+name, filepath.Join(localRoot, dlcDownloadName(baseName, index)), progress); err != nil {
			return err
		}
	}
	return nil
}

func ps4DownloadName(game domain.Game) string {
	titleID := strings.ToUpper(titleIDPattern.FindString(game.ID))
	if titleID == "" {
		return ps3ftp.DownloadName(game)
	}
	if strings.EqualFold(strings.TrimSpace(game.Title), titleID) || strings.TrimSpace(game.Title) == "" {
		return titleID
	}
	title := ps3ftp.DownloadName(domain.Game{Title: game.Title, RemotePath: game.RemotePath})
	return title + " - " + titleID
}

func orderedPKGNames(names []string) []string {
	packages := make([]string, 0, len(names))
	for _, name := range names {
		if strings.EqualFold(path.Ext(name), ".pkg") {
			packages = append(packages, name)
		}
	}
	sort.Slice(packages, func(i, j int) bool {
		iPrimary := strings.EqualFold(packages[i], "patch.pkg")
		jPrimary := strings.EqualFold(packages[j], "patch.pkg")
		if iPrimary != jPrimary {
			return iPrimary
		}
		a, b := strings.ToLower(packages[i]), strings.ToLower(packages[j])
		if a == b {
			return packages[i] < packages[j]
		}
		return a < b
	})
	return packages
}

func patchDownloadName(baseName string, index int) string {
	if index == 0 {
		return baseName + ".patch.pkg"
	}
	return fmt.Sprintf("%s.patch%02d.pkg", baseName, index)
}

func dlcDownloadName(baseName string, index int) string {
	if index == 0 {
		return baseName + ".DLC.pkg"
	}
	return fmt.Sprintf("%s.DLC%02d.pkg", baseName, index)
}

func (s *Service) RemoteGames(ctx context.Context, ip string) ([]domain.Game, error) {
	remoteRoot := "/user/app"
	var names []string
	if s.httpPull != nil && (s.FTP == nil || s.FTP.RemoteRoot == "" || path.Clean(s.FTP.RemoteRoot) == "/user/app") {
		shared, err := s.httpPull.catalog(ctx, ip)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		for id := range shared {
			names = append(names, id)
		}
	} else {
		var err error
		remoteRoot, names, err = s.remoteFTPGames(ctx, ip)
		if err != nil {
			return nil, err
		}
	}
	s.mu.RLock()
	local := copyPackages(s.local)
	s.mu.RUnlock()
	items := make([]domain.Game, 0, len(names))
	for _, name := range names {
		item := domain.Game{
			ID:         strings.ToUpper(titleIDPattern.FindString(name)),
			Title:      name,
			RemotePath: path.Join(remoteRoot, name),
			Installed:  true,
			State:      domain.StateInstalled,
		}
		for _, pkg := range local {
			if item.ID != "" && strings.EqualFold(pkg.TitleID, item.ID) {
				item.Title = pkg.Title
				item.Version = pkg.Version
				break
			}
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Title) < strings.ToLower(items[j].Title) })
	return items, nil
}

func (s *Service) remoteFTPGames(ctx context.Context, ip string) (string, []string, error) {
	remoteRoot := s.FTP.RemoteRoot
	names, err := s.FTP.Names(ctx, ip, remoteRoot)
	if err != nil && path.Clean(remoteRoot) != "/user/app" {
		// Older releases defaulted this setting to /data/games, which is a
		// staging location rather than the PS4's installed application tree.
		// Preserve explicit/custom roots when they work, but recover cleanly
		// from the legacy default on a normal GoldHEN filesystem.
		remoteRoot = "/user/app"
		names, err = s.FTP.Names(ctx, ip, remoteRoot)
	}
	if err != nil {
		return "", nil, fmt.Errorf("list remote PS4 games in %s: %w", remoteRoot, err)
	}
	return remoteRoot, names, nil
}

func (s *Service) EnqueuePull(ctx context.Context, consoleIP string, gameIDs []string, stopOnError bool) ([]domain.Transfer, error) {
	remote, err := s.RemoteGames(ctx, consoleIP)
	if err != nil {
		return nil, err
	}
	if len(gameIDs) == 0 {
		return nil, fmt.Errorf("game_ids cannot be empty")
	}
	selected := make([]domain.Game, 0, len(gameIDs))
	for _, wanted := range gameIDs {
		found := false
		for _, game := range remote {
			if strings.EqualFold(game.ID, wanted) || strings.EqualFold(game.Title, wanted) || games.NormalizeTitle(game.Title) == games.NormalizeTitle(wanted) {
				selected = append(selected, game)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown remote PS4 game %q", wanted)
		}
	}
	return s.Pulls.Enqueue(selected, consoleIP, transfers.Options{StopOnError: stopOnError})
}

func NewService(gameDir, remoteGameDir, listen, advertiseURL string, rpiPort, workers int, scanTimeout, requestTimeout time.Duration, events Publisher) *Service {
	if gameDir == "" {
		gameDir = "./ps4-games"
	}
	if rpiPort == 0 {
		rpiPort = DefaultRPIPort
	}
	if scanTimeout <= 0 {
		scanTimeout = 500 * time.Millisecond
	}
	client := NewRPIClient(rpiPort, requestTimeout)
	ftpService := &ps3ftp.Service{User: "anonymous", Timeout: requestTimeout, Port: "2121", RemoteRoot: remoteGameDir}
	content := NewContentServer(listen, advertiseURL, gameDir)
	covers := &CoverCache{}
	tasks := NewFileTaskStore(filepath.Join(gameDir, ".rpi-pending-tasks.json"))
	queue := NewQueue(client, content, events, tasks)
	// Reconciliation may block on an unreachable console (up to the RPI
	// request timeout per orphaned task), so it runs off the startup path.
	go queue.ReconcileOrphanedTasks(context.Background())
	httpPull := newHTTPPull(rpiPort, requestTimeout)
	service := &Service{
		GameDir: gameDir, RPI: client, FTP: ftpService, httpPull: httpPull, Pulls: transfers.NewDownload(pullDownloader{ftp: ftpService, http: httpPull}, events, gameDir, domain.PlatformPS4), Content: content, Covers: covers, events: events,
		Scanner:  &scanner.Scanner{Detector: client, Workers: workers, Timeout: scanTimeout, DetectionTimeout: requestTimeout, Port: fmt.Sprint(rpiPort)},
		Queue:    queue,
		consoles: make(map[string]domain.Console),
	}
	fpkgiHandler := service.FPKGiHandler()
	content.Mount(FPKGiPrefix, fpkgiHandler)
	for _, prefix := range FPKGiAliasPrefixes {
		content.Mount(prefix, fpkgiHandler)
	}
	return service
}

func (s *Service) LocalPackages(ctx context.Context, override string) ([]Package, error) {
	root := s.GameDir
	if override != "" {
		root = override
	}
	items, err := s.Library.Scan(ctx, root)
	if err != nil {
		return nil, err
	}
	extracted, failures := s.Covers.Populate(ctx, root, items)
	if extracted > 0 {
		s.publish("ps4.covers.cached", map[string]any{"platform": Platform, "extracted": extracted, "directory": filepath.Join(root, "covers")})
	}
	if len(failures) > 0 {
		s.publish("ps4.covers.failed", map[string]any{"platform": Platform, "failures": failures})
	}
	s.Content.SetRoot(root)
	s.mu.Lock()
	s.local = items
	s.mu.Unlock()
	s.publish("ps4.games.loaded", map[string]any{"platform": Platform, "count": len(items)})
	return copyPackages(items), nil
}

func (s *Service) CachedPackages() []Package {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return copyPackages(s.local)
}

func (s *Service) CoverStatus() CoverStatus { return s.Covers.Status(s.GameDir) }

func (s *Service) Cover(id string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, pkg := range s.local {
		if pkg.ID != id || pkg.CoverPath == "" {
			continue
		}
		root, rootErr := filepath.EvalSymlinks(s.GameDir)
		cover, coverErr := filepath.EvalSymlinks(pkg.CoverPath)
		if rootErr != nil || coverErr != nil {
			return "", false
		}
		root, rootErr = filepath.Abs(root)
		cover, coverErr = filepath.Abs(cover)
		if rootErr != nil || coverErr != nil {
			return "", false
		}
		relative, err := filepath.Rel(root, cover)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return cover, true
		}
	}
	return "", false
}

func (s *Service) Scan(ctx context.Context, cidr string, workers int) ([]domain.Console, error) {
	scanService := *s.Scanner
	if workers > 0 {
		if workers > 256 {
			return nil, fmt.Errorf("workers must be between 1 and 256")
		}
		scanService.Workers = workers
	}
	s.publish("ps4.scan.started", map[string]any{"platform": Platform, "cidr": cidr, "api_port": s.RPI.Port})
	result, err := scanService.Scan(ctx, cidr, func(console domain.Console) {
		console.Platform, console.APIPort = domain.PlatformPS4, s.RPI.Port
		console.FTPOnline = false
		s.mu.Lock()
		s.consoles[console.ID] = console
		s.mu.Unlock()
		s.publish("ps4.scan.host_found", console)
	})
	for i := range result {
		result[i].Platform, result[i].APIPort, result[i].FTPOnline = domain.PlatformPS4, s.RPI.Port, false
	}
	if err == nil {
		s.publish("ps4.scan.completed", map[string]any{"platform": Platform, "cidr": cidr, "count": len(result)})
	}
	return result, err
}

// PruneOffline re-probes every known console and forgets the ones that no
// longer answer, returning their IDs.
func (s *Service) PruneOffline(ctx context.Context) []string {
	s.mu.RLock()
	hosts := make([]string, 0, len(s.consoles))
	for id := range s.consoles {
		hosts = append(hosts, id)
	}
	s.mu.RUnlock()
	offline := scanner.Offline(ctx, s.Scanner.Detector, hosts, s.Scanner.DetectionTimeout)
	s.mu.Lock()
	for _, id := range offline {
		delete(s.consoles, id)
	}
	s.mu.Unlock()
	s.publish("ps4.consoles.pruned", map[string]any{"removed": offline})
	return offline
}

func (s *Service) AddConsole(ctx context.Context, ip string) (domain.Console, error) {
	ip, err := validateIP(ip)
	if err != nil {
		return domain.Console{}, err
	}
	detected, _, err := s.RPI.Detect(ctx, ip)
	if err != nil {
		return domain.Console{}, fmt.Errorf("connect to PS4 Remote Package Installer %s:%d: %w", ip, s.RPI.Port, err)
	}
	if !detected {
		return domain.Console{}, fmt.Errorf("%s:%d is not a PS4 Remote Package Installer", ip, s.RPI.Port)
	}
	console := domain.Console{ID: ip, IP: ip, Platform: domain.PlatformPS4, APIPort: s.RPI.Port, Detected: true, LastSeen: time.Now()}
	s.applyStorage(ctx, &console)
	s.mu.Lock()
	s.consoles[ip] = console
	s.mu.Unlock()
	s.publish("ps4.console.connected", console)
	return console, nil
}

// applyStorage fills the console's storage figures from Remote Package
// Installer's get_free_space endpoint. It is best-effort: an older installer
// without the endpoint, or a transient error, leaves the fields untouched
// rather than failing the caller. FTP is deliberately not used here because
// GoldHEN's built-in FTP server exposes no free-space command.
func (s *Service) applyStorage(ctx context.Context, console *domain.Console) {
	capacity, err := s.RPI.FreeSpace(ctx, console.IP)
	if err != nil {
		return
	}
	console.StorageFree, console.StorageUsed, console.StorageTotal = capacity.Free, capacity.Used, capacity.Total
}

func (s *Service) EnsureConsole(ip string) (domain.Console, error) {
	ip, err := validateIP(ip)
	if err != nil {
		return domain.Console{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if console, ok := s.consoles[ip]; ok {
		return console, nil
	}
	console := domain.Console{ID: ip, IP: ip, Platform: domain.PlatformPS4, APIPort: s.RPI.Port}
	s.consoles[ip] = console
	return console, nil
}

func (s *Service) Consoles() []domain.Console {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]domain.Console, 0, len(s.consoles))
	for _, console := range s.consoles {
		items = append(items, console)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].IP < items[j].IP })
	return items
}

func (s *Service) Console(id string) (domain.Console, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	console, ok := s.consoles[id]
	return console, ok
}

func (s *Service) Compare(ctx context.Context, ip string) ([]Package, error) {
	console, err := s.EnsureConsole(ip)
	if err != nil {
		return nil, err
	}
	items := s.CachedPackages()
	if items == nil {
		items, err = s.LocalPackages(ctx, "")
		if err != nil {
			return nil, err
		}
	}
	installedByTitle := make(map[string]bool)
	for i := range items {
		if items[i].TitleID == "" {
			continue
		}
		installed, ok := installedByTitle[items[i].TitleID]
		if !ok {
			installed, err = s.RPI.IsInstalled(ctx, ip, items[i].TitleID)
			if err != nil {
				return nil, fmt.Errorf("check %s on PS4 %s: %w", items[i].TitleID, ip, err)
			}
			installedByTitle[items[i].TitleID] = installed
		}
		// RPI's is_exists endpoint reports whether the base title exists. It
		// cannot prove that a particular patch, DLC, or license is installed,
		// so only the base package claims Installed. Every package in the
		// title carries the title-level answer so the UI can badge a group
		// whose base PKG is not in the local library.
		items[i].TitleInstalled = installed
		if items[i].Format == "pkg-game" {
			items[i].Installed = installed
		}
	}
	count := 0
	for _, installed := range installedByTitle {
		if installed {
			count++
		}
	}
	console.Detected, console.GameCount, console.LastSeen = true, count, time.Now()
	s.applyStorage(ctx, &console)
	s.mu.Lock()
	s.consoles[ip] = console
	s.mu.Unlock()
	s.publish("ps4.games.compared", map[string]any{"platform": Platform, "console_id": ip, "count": len(items)})
	return items, nil
}

func (s *Service) Enqueue(consoleIP string, packageIDs []string, stopOnError bool) ([]Job, error) {
	if _, err := s.EnsureConsole(consoleIP); err != nil {
		return nil, err
	}
	if len(packageIDs) == 0 {
		return nil, fmt.Errorf("package_ids cannot be empty")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	selected := make([]Package, 0, len(packageIDs))
	seen := make(map[string]bool)
	for _, wanted := range packageIDs {
		for _, pkg := range s.local {
			if !seen[wanted] && pkg.ID == wanted {
				selected = append(selected, pkg)
				seen[wanted] = true
				break
			}
		}
		if !seen[wanted] {
			return nil, fmt.Errorf("unknown local PS4 package %q", wanted)
		}
	}
	sortForInstall(selected)
	return s.Queue.Enqueue(selected, consoleIP, stopOnError)
}

// sortForInstall reorders a batch so a base game named as such by its file name
// runs first of all, and so each title's base game is installed before
// the patch and DLC that depend on it. Remote Package Installer rejects a patch
// or DLC whose base title is not yet installed, so base packages must run first
// regardless of the order they were selected in. Titles keep the order in which
// they were first selected, so selecting several games does not shuffle them.
func sortForInstall(packages []Package) {
	firstSeen := make(map[string]int, len(packages))
	for i := range packages {
		key := titleGroupKey(packages[i])
		if _, ok := firstSeen[key]; !ok {
			firstSeen[key] = i
		}
	}
	sort.SliceStable(packages, func(i, j int) bool {
		// A base game identified by its file name leads the batch outright,
		// ahead of every other title, and keeps its selected order among its
		// peers. Everything after it is grouped by title as usual.
		if packages[i].NamedBase != packages[j].NamedBase {
			return packages[i].NamedBase
		}
		ki, kj := firstSeen[titleGroupKey(packages[i])], firstSeen[titleGroupKey(packages[j])]
		if ki != kj {
			return ki < kj
		}
		return installOrderRank(packages[i].Format) < installOrderRank(packages[j].Format)
	})
}

// titleGroupKey groups the packages that belong to the same game. Patches and
// DLC carry the base game's title ID, so they group with it; a package without
// a title ID (e.g. a fake PKG built from a non-CUSA title) forms its own group
// keyed by its unique ID so its selected position is preserved.
func titleGroupKey(pkg Package) string {
	if pkg.TitleID != "" {
		return strings.ToUpper(pkg.TitleID)
	}
	return "id:" + pkg.ID
}

// installOrderRank ranks package formats by install order within a title:
// base game first, then patch, then DLC, then license. Unclassified packages
// are treated as base-level content so they are never deferred behind a patch
// that might depend on them.
func installOrderRank(format string) int {
	switch format {
	case "pkg-game":
		return 0
	case "pkg-patch":
		return 2
	case "pkg-dlc":
		return 3
	case "pkg-license":
		return 4
	default:
		return 1
	}
}

func (s *Service) ContentStatus() map[string]any {
	status := map[string]any{"listen": s.Content.Listen, "advertise_url": s.Content.AdvertiseURL, "configured": true, "running": s.Content.Running(), "rpi_port": s.RPI.Port}
	if err := s.Content.AdvertiseError(); err != nil {
		status["configured"] = false
		status["configuration_error"] = err.Error()
	}
	return status
}

func (s *Service) Close(ctx context.Context) error {
	if err := s.Queue.Close(ctx); err != nil {
		return err
	}
	if err := s.Pulls.Close(ctx); err != nil {
		return err
	}
	return s.Content.Close(ctx)
}

func (s *Service) publish(event string, payload any) {
	if s.events != nil {
		s.events.Publish(event, payload)
	}
}

func validateIP(value string) (string, error) {
	value = strings.TrimSpace(value)
	parsed := net.ParseIP(value)
	if parsed == nil || parsed.To4() == nil {
		return "", fmt.Errorf("invalid IPv4 address")
	}
	if !parsed.IsPrivate() && !parsed.IsLoopback() && !parsed.IsLinkLocalUnicast() {
		return "", fmt.Errorf("PS4 address must be private or local")
	}
	return parsed.String(), nil
}

func copyPackages(items []Package) []Package {
	if items == nil {
		return nil
	}
	result := make([]Package, len(items))
	for i := range items {
		result[i] = items[i]
		result[i].Parts = append([]PackagePart(nil), items[i].Parts...)
	}
	return result
}
