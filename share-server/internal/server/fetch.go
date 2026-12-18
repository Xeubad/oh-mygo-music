package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	remoteFetchTimeout = 4 * time.Minute
	maxRemoteRedirects = 5
	maxRemoteURLLen    = 4096
)

var allowedRemoteHeaders = map[string]bool{
	"referer":         true,
	"user-agent":      true,
	"origin":          true,
	"accept":          true,
	"accept-language": true,
}

type remoteAudio struct {
	URL     string
	Demuxer string
	Headers map[string]string
}

func parseRemoteAudio(m Metadata) (remoteAudio, bool) {
	rawURL := strings.TrimSpace(m.AudioURL)
	if rawURL == "" || len(rawURL) > maxRemoteURLLen {
		return remoteAudio{}, false
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return remoteAudio{}, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return remoteAudio{}, false
	}
	demuxer, ok := remoteAudioDemuxer(m.AudioType)
	if !ok {
		return remoteAudio{}, false
	}
	headers := make(map[string]string, len(m.AudioHeaders))
	for name, value := range m.AudioHeaders {
		key := strings.ToLower(strings.TrimSpace(name))
		if !allowedRemoteHeaders[key] {
			return remoteAudio{}, false
		}
		if len(value) > 2048 || strings.ContainsAny(value, "\r\n\x00") {
			return remoteAudio{}, false
		}
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			headers[key] = trimmed
		}
	}
	return remoteAudio{URL: rawURL, Demuxer: demuxer, Headers: headers}, true
}

func remoteAudioDemuxer(kind string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "mp3":
		return "mp3", true
	case "m4a", "mp4":
		return "mov", true
	case "aac":
		return "aac", true
	case "flac":
		return "flac", true
	case "ogg":
		return "ogg", true
	case "wav":
		return "wav", true
	default:
		return "", false
	}
}

var blockedIPPrefixes = func() []netip.Prefix {
	cidrs := []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/128",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
		"ff00::/8",
		"2001:db8::/32",
	}
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, cidr := range cidrs {
		out = append(out, netip.MustParsePrefix(cidr))
	}
	return out
}()

func isSafePublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, prefix := range blockedIPPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func newRemoteHTTPClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil, // Never route untrusted remote fetches through a local proxy.
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowPrivate {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var safe []net.IPAddr
			for _, ip := range ips {
				if !isSafePublicIP(ip.IP) {
					return nil, fmt.Errorf("remote host %q resolved to blocked address", host)
				}
				safe = append(safe, ip)
			}
			if len(safe) == 0 {
				return nil, fmt.Errorf("remote host %q resolved to no addresses", host)
			}
			var lastErr error
			for _, ip := range safe {
				target := net.JoinHostPort(ip.String(), port)
				conn, dialErr := dialer.DialContext(ctx, network, target)
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	return &http.Client{
		Transport: transport,
		Timeout:   remoteFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRemoteRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.User != nil || req.URL.Hostname() == "" {
				return errors.New("invalid redirect target")
			}
			scheme := strings.ToLower(req.URL.Scheme)
			if scheme != "http" && scheme != "https" {
				return errors.New("unsupported redirect scheme")
			}
			if len(via) > 0 && !strings.EqualFold(via[0].URL.Host, req.URL.Host) {
				req.Header.Del("Referer")
				req.Header.Del("Origin")
			}
			return nil
		},
	}
}

func (s *Server) registerFetch(id string, cancel context.CancelFunc) {
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	if s.fetches == nil {
		s.fetches = make(map[string]context.CancelFunc)
	}
	s.fetches[id] = cancel
}

func (s *Server) unregisterFetch(id string) {
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	delete(s.fetches, id)
}

func (s *Server) cancelFetch(id string) {
	s.fetchMu.Lock()
	cancel := s.fetches[id]
	s.fetchMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Server) startRemoteFetch(share Share, remote remoteAudio) {
	ctx, cancel := context.WithTimeout(s.baseCtx, remoteFetchTimeout+audioRequestTimeout)
	s.registerFetch(share.ID, cancel)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.unregisterFetch(share.ID)
		defer cancel()
		s.runRemoteFetch(ctx, share, remote)
	}()
}

func (s *Server) runRemoteFetch(ctx context.Context, share Share, remote remoteAudio) {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	case <-ctx.Done():
		s.store.FallbackAwaitingUpload(share.ID)
		return
	}

	inputPath, err := s.downloadRemoteAudio(ctx, remote)
	if err != nil {
		s.logger.Warn("remote share audio download failed; falling back to client upload", "share", share.ID, "error", err)
		s.store.FallbackAwaitingUpload(share.ID)
		return
	}
	defer os.Remove(inputPath)

	if _, err := s.store.BeginFetchedAudio(share.ID); err != nil {
		return
	}

	output, err := os.CreateTemp(s.store.TempDir(), "transcode-*.mp3")
	if err != nil {
		s.store.FallbackAwaitingUpload(share.ID)
		return
	}
	outputPath := output.Name()
	_ = output.Close()
	_ = os.Remove(outputPath)
	defer os.Remove(outputPath)

	var clip *Clip
	if share.Metadata.Mode == "clip" {
		clip = &Clip{StartMs: share.Metadata.ClipStartMs, EndMs: share.Metadata.ClipEndMs}
	}
	transcodeCtx, cancel := context.WithTimeout(ctx, audioRequestTimeout)
	defer cancel()
	if err := s.transcoder.Transcode(transcodeCtx, AudioInput{Path: inputPath, Demuxer: remote.Demuxer}, clip, outputPath); err != nil {
		s.logger.Warn("remote share audio transcode failed; falling back to client upload", "share", share.ID, "error", err)
		s.store.FallbackAwaitingUpload(share.ID)
		return
	}

	durationMs := share.Metadata.DurationMs
	if clip != nil {
		durationMs = clip.EndMs - clip.StartMs
	}
	if _, err := s.store.FinishAudio(share.ID, outputPath, durationMs); err != nil {
		s.store.FallbackAwaitingUpload(share.ID)
	}
}

func (s *Server) downloadRemoteAudio(ctx context.Context, remote remoteAudio) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, remoteFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, remote.URL, nil)
	if err != nil {
		return "", err
	}
	for key, value := range remote.Headers {
		req.Header.Set(key, value)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Oh-MyGo-Share/1.0")
	}
	resp, err := s.remoteHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return "", fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxAudioBytes {
		return "", errors.New("remote audio exceeds size limit")
	}

	file, err := os.CreateTemp(s.store.TempDir(), "remote-*")
	if err != nil {
		return "", err
	}
	written, copyErr := io.Copy(file, io.LimitReader(resp.Body, maxAudioBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(file.Name())
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(file.Name())
		return "", closeErr
	}
	if written == 0 {
		_ = os.Remove(file.Name())
		return "", errors.New("remote audio is empty")
	}
	if written > maxAudioBytes {
		_ = os.Remove(file.Name())
		return "", errors.New("remote audio exceeds size limit")
	}
	return file.Name(), nil
}
