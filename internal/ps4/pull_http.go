package ps4

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	ps3ftp "ps3mgr/internal/ftp"
)

const (
	pullIdleTimeout = 30 * time.Second
	pullAttempts    = 3
)

var (
	errHTTPPullUnavailable = errors.New("PS4 HTTP download service unavailable")
	errRetryHTTPPull       = errors.New("retryable PS4 HTTP download")
)

type httpPull struct {
	port   string
	client *http.Client
}

type pullConn struct {
	net.Conn
}

func (c pullConn) Read(buffer []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(pullIdleTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(buffer)
}

type sharedTitle struct {
	base    bool
	patches []string
	dlc     []string
}

func newHTTPPull(port int, timeout time.Duration) *httpPull {
	if timeout <= 0 || timeout > 5*time.Second {
		timeout = 5 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	return &httpPull{port: strconv.Itoa(port), client: &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				conn, err := dialer.DialContext(ctx, network, address)
				if err != nil {
					return nil, err
				}
				return pullConn{conn}, nil
			},
			ResponseHeaderTimeout: timeout,
			IdleConnTimeout:       30 * time.Second,
			DisableCompression:    true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (p *httpPull) request(ctx context.Context, ip, route string) (*http.Request, error) {
	ip, err := validateIP(ip)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(ip, p.port)+route, nil)
}

func safeShareComponent(value string) bool {
	if value == "" || len(value) > 255 || value == "." || value == ".." {
		return false
	}
	for _, c := range value {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-", c) {
			return false
		}
	}
	return true
}

func (p *httpPull) catalog(ctx context.Context, ip string) (map[string]sharedTitle, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := p.request(ctx, ip, "/api/packages")
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errHTTPPullUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", errHTTPPullUnavailable, resp.StatusCode)
	}
	const maxCatalog = 1 << 20
	body := &io.LimitedReader{R: resp.Body, N: maxCatalog + 1}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 512), 512)
	if !scanner.Scan() || scanner.Text() != "rpi-ps4-packages-v1" {
		return nil, errHTTPPullUnavailable
	}
	titles := make(map[string]sharedTitle)
	seen := make(map[string]bool)
	complete := false
	for scanner.Scan() {
		if complete {
			return nil, fmt.Errorf("extra data after PS4 HTTP catalog")
		}
		if scanner.Text() == "end" {
			complete = true
			continue
		}
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid PS4 HTTP catalog entry")
		}
		id, kind, route := fields[0], fields[1], fields[2]
		if len(id) != 9 || !strings.HasPrefix(id, "CUSA") || titleIDPattern.FindString(id) != id {
			return nil, fmt.Errorf("invalid PS4 HTTP catalog title %q", id)
		}
		if seen[route] {
			continue
		}
		title := titles[id]
		switch kind {
		case "base":
			if route != "/"+id {
				return nil, fmt.Errorf("invalid PS4 HTTP base route for %s", id)
			}
			title.base = true
		case "patch", "dlc":
			name, ok := strings.CutPrefix(route, "/"+id+"/"+kind+"/")
			if !ok || !safeShareComponent(name) || kind == "patch" && !strings.EqualFold(path.Ext(name), ".pkg") {
				return nil, fmt.Errorf("invalid PS4 HTTP %s route for %s", kind, id)
			}
			if kind == "patch" {
				title.patches = append(title.patches, name)
			} else {
				title.dlc = append(title.dlc, name)
			}
		default:
			return nil, fmt.Errorf("unknown PS4 HTTP package type %q", kind)
		}
		seen[route] = true
		titles[id] = title
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read PS4 HTTP catalog: %w", err)
	}
	if body.N == 0 {
		return nil, fmt.Errorf("PS4 HTTP catalog exceeds %d bytes", maxCatalog)
	}
	if !complete {
		return nil, fmt.Errorf("incomplete PS4 HTTP catalog")
	}
	for id, title := range titles {
		if !title.base {
			delete(titles, id)
			continue
		}
		title.patches = orderedPKGNames(title.patches)
		sort.Slice(title.dlc, func(i, j int) bool {
			a, b := strings.ToLower(title.dlc[i]), strings.ToLower(title.dlc[j])
			if a == b {
				return title.dlc[i] < title.dlc[j]
			}
			return a < b
		})
		titles[id] = title
	}
	return titles, nil
}

type completedHTTPPull struct {
	URL      string
	ETag     string
	Size     int64
	Modified time.Time
}

func (p *httpPull) reusablePackage(req *http.Request, destination, recordPath string) int64 {
	data, err := os.ReadFile(recordPath)
	if err != nil {
		return 0
	}
	var record completedHTTPPull
	if json.Unmarshal(data, &record) != nil || record.URL != req.URL.String() ||
		record.Size <= 0 || !strongETag(record.ETag) {
		return 0
	}
	info, err := os.Lstat(destination)
	if err != nil || !info.Mode().IsRegular() || info.Size() != record.Size ||
		!record.Modified.Equal(info.ModTime()) {
		return 0
	}

	head := req.Clone(req.Context())
	head.Method = http.MethodHead
	resp, err := p.client.Do(head)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength != record.Size ||
		resp.Header.Get("ETag") != record.ETag {
		return 0
	}
	return record.Size
}

func (p *httpPull) download(ctx context.Context, ip, route, destination string, progress func(ps3ftp.Progress)) error {
	req, err := p.request(ctx, ip, route)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	recordPath := destination + ".http.complete"
	if size := p.reusablePackage(req, destination, recordPath); size > 0 {
		if progress != nil {
			progress(ps3ftp.Progress{File: filepath.Base(destination), Key: route, Delta: size, Total: size})
		}
		return nil
	}

	var reported int64
	for attempt := 0; attempt < pullAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var completed int64
		err = p.downloadAttempt(req.Clone(ctx), destination, recordPath, func(value ps3ftp.Progress) {
			completed += value.Delta
			value.Delta = completed - reported
			reported = completed
			if progress != nil {
				progress(value)
			}
		})
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !errors.Is(err, errRetryHTTPPull) || attempt+1 == pullAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
		}
	}
	return err
}

func (p *httpPull) downloadAttempt(req *http.Request, destination, recordPath string, progress func(ps3ftp.Progress)) error {
	route := req.URL.Path
	part := destination + ".http.part"
	validatorPath := part + ".etag"
	var offset int64
	var validator string
	prefix := req.URL.String() + "\n"
	if saved, err := os.ReadFile(validatorPath); err == nil {
		if tag, ok := strings.CutPrefix(string(saved), prefix); ok && strongETag(tag) {
			if info, err := os.Stat(part); err == nil && info.Mode().IsRegular() {
				offset, validator = info.Size(), tag
			}
		}
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		req.Header.Set("If-Range", validator)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", errRetryHTTPPull, err)
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 {
		resp.Body.Close()
		offset = 0
		req.Header.Del("Range")
		req.Header.Del("If-Range")
		resp, err = p.client.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %w", errRetryHTTPPull, err)
		}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("%w: download %s returned HTTP %d", errRetryHTTPPull, route, resp.StatusCode)
	}

	tag := resp.Header.Get("ETag")
	if resp.ContentLength <= 0 {
		return fmt.Errorf("PS4 HTTP download %s returned HTTP %d without a package length", route, resp.StatusCode)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		offset = 0
	case http.StatusPartialContent:
		if offset <= 0 || tag != validator || resp.ContentLength > (1<<63-1)-offset {
			return fmt.Errorf("invalid PS4 partial response for %s", route)
		}
		total := offset + resp.ContentLength
		if received := resp.Header.Get("Content-Range"); received != fmt.Sprintf("bytes %d-%d/%d", offset, total-1, total) {
			return fmt.Errorf("invalid PS4 Content-Range for %s: %s", route, received)
		}
	default:
		return fmt.Errorf("PS4 HTTP download %s returned HTTP %d", route, resp.StatusCode)
	}

	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if offset > 0 {
		flags = os.O_WRONLY
	}
	file, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	if offset == 0 {
		if err := os.Remove(validatorPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if strongETag(tag) {
			if err := os.WriteFile(validatorPath, []byte(prefix+tag), 0o600); err != nil {
				return err
			}
		}
	} else {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.Size() != offset {
			return fmt.Errorf("partial PS4 package changed while resuming")
		}
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}

	total := offset + resp.ContentLength
	report := func(delta int64) {
		progress(ps3ftp.Progress{File: filepath.Base(destination), Key: route, Delta: delta, Total: total})
	}
	report(offset)
	writer := &pullProgressWriter{writer: file, report: report}
	written, err := io.Copy(writer, resp.Body)
	if writer.err != nil {
		return fmt.Errorf("write %s: %w", destination, writer.err)
	}
	if err != nil {
		return fmt.Errorf("%w: download %s: %w", errRetryHTTPPull, route, err)
	}
	if written != resp.ContentLength {
		return fmt.Errorf("%w: short download for %s: got %d of %d bytes", errRetryHTTPPull, route, written, resp.ContentLength)
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Remove the old record before replacing the file so a stale record
	// cannot match the new package after an interrupted commit.
	if err := os.Remove(recordPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(part, destination); err != nil {
		return err
	}
	os.Remove(validatorPath)
	if strongETag(tag) {
		record, err := json.Marshal(completedHTTPPull{
			URL: req.URL.String(), ETag: tag, Size: total, Modified: info.ModTime(),
		})
		if err == nil {
			// A missing or incomplete record only means the next pull
			// re-downloads the package.
			_ = os.WriteFile(recordPath, record, 0o600)
		}
	}
	return nil
}

func strongETag(tag string) bool {
	return len(tag) >= 2 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], "\"\r\n")
}

type pullProgressWriter struct {
	writer io.Writer
	report func(int64)
	err    error
}

func (w *pullProgressWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	w.err = err
	if n > 0 {
		w.report(int64(n))
	}
	return n, err
}
