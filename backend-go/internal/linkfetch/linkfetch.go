// Package linkfetch fetches the bytes behind a link for POST /api/pictures/from-link (port of
// backend/app/linkfetch.py): only from the public internet, never from the home network the server stands in.
//
// Every hop (the link and each redirect) is checked the same way: http or https on port 80 or 443, a host that is a
// valid name or an address, and every address it resolves to public. The check and the connection are one step: the
// name is looked up once, inside the dialler, and the connection goes to an address that was just checked; the
// socket's own address is checked again before it connects (net.Dialer.Control). A second DNS answer therefore
// cannot lead somewhere else, and no proxy from the environment can stand between the check and the server.
package linkfetch

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/idna"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

const (
	maxRedirects = 3
	// For the whole fetch, all hops and the name lookups together
	totalTimeout = 10 * time.Second
	userAgent    = "family-survey"
)

// Resolver is the list of addresses of a host name.
type Resolver func(ctx context.Context, host string) ([]netip.Addr, error)

// Fetcher fetches links. The zero value is the real one; the fields are what tests replace.
type Fetcher struct {
	// resolve looks a name up (nil: the system's resolver)
	resolve Resolver
	// allow decides whether an address may be connected to (nil: IsPublic)
	allow func(netip.Addr) bool
	// dialPort is the port actually dialled for the one the link names (nil: the same)
	dialPort func(int) int
	// tlsConfig is the client's TLS configuration (nil: the system's roots)
	tlsConfig *tls.Config
	// timeout is the total time (0: 10 s), maxBytes the body's limit (0: limits.MaxUploadBytes)
	timeout  time.Duration
	maxBytes int64
}

// Fetch is the bytes behind the link. Refused (400): link_not_allowed (not http(s) on 80/443, a host that cannot be
// a name, or an address that is not public, also after a redirect), link_failed (unreachable, an HTTP error, too
// slow, too many redirects), link_too_big (past limits.MaxUploadBytes). A cancelled ctx gives ctx's error.
func Fetch(ctx context.Context, link string) ([]byte, error) {
	return (&Fetcher{}).Fetch(ctx, link)
}

func refuse(code string) error { return apierr.New(http.StatusBadRequest, code, nil) }

// Fetch is the package's Fetch with this fetcher's settings.
func (f *Fetcher) Fetch(ctx context.Context, link string) ([]byte, error) {
	timeout := f.timeout
	if timeout == 0 {
		timeout = totalTimeout
	}
	inner, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, err := f.run(inner, link)
	if err == nil {
		return data, nil
	}
	var refused *apierr.Error
	switch {
	case errors.As(err, &refused):
		return nil, refused
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	// Anything else, the deadline included, is a link that did not work
	return nil, refuse("link_failed")
}

func (f *Fetcher) run(ctx context.Context, link string) ([]byte, error) {
	transport := &http.Transport{
		// No proxy from the environment: the connection must go to the checked address
		Proxy:       nil,
		DialContext: f.dialContext,
		// Every hop connects, and so is checked, afresh
		DisableKeepAlives: true,
		// The body is asked for unpacked: a small packed body could unpack to far more than the limit
		DisableCompression: true,
		TLSClientConfig:    f.tlsConfig,
	}
	// Required for the 10 s deadline: Go's Transport dials on a context without the request's deadline, and this
	// cancels the dials still pending when the fetch is over.
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	current := link
	for range maxRedirects + 1 {
		u, err := parse(current)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, refuse("link_not_allowed")
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept-Encoding", "identity")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		next, body, err := f.answer(resp, u)
		if err != nil || body != nil {
			return body, err
		}
		current = next
	}
	return nil, refuse("link_failed")
}

// answer reads one hop's response: the link it redirects to, or else the body.
func (f *Fetcher) answer(resp *http.Response, u *url.URL) (next string, body []byte, err error) {
	defer resp.Body.Close()
	location := resp.Header.Get("Location")
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		if location != "" {
			// Relative to the link as written, not to the address it went to
			target, err := u.Parse(location)
			if err != nil {
				return "", nil, refuse("link_not_allowed")
			}
			return target.String(), nil, nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		return "", nil, refuse("link_failed")
	}
	max := f.maxBytes
	if max == 0 {
		max = limits.MaxUploadBytes
	}
	if resp.ContentLength > max {
		return "", nil, refuse("link_too_big")
	}
	// Read only as far as the limit: one byte more is enough to know
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return "", nil, err
	}
	if int64(len(data)) > max {
		return "", nil, refuse("link_too_big")
	}
	if data == nil {
		data = []byte{}
	}
	return "", data, nil
}

// parse is the link, if it may be fetched at all: http or https, a host, port 80 or 443, a host that can be a name.
// The link's credentials are dropped (never sent) and a non-ASCII host becomes its ASCII form.
func parse(link string) (*url.URL, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, refuse("link_not_allowed")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := u.Hostname()
	if (u.Scheme != "http" && u.Scheme != "https") || host == "" {
		return nil, refuse("link_not_allowed")
	}
	if port := u.Port(); port != "" && port != "80" && port != "443" {
		return nil, refuse("link_not_allowed")
	}
	u.User = nil
	if _, err := netip.ParseAddr(host); err != nil {
		ascii, ok := asciiName(host)
		if !ok {
			return nil, refuse("link_not_allowed")
		}
		// The port written in the link stays with the name
		port := u.Port()
		host = ascii
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		u.Host = host
		if port != "" {
			u.Host = host + ":" + port
		}
	}
	return u, nil
}

// asciiName is the host name as it is looked up, if it can be one: no empty label (but one dot at the end) and none
// over 63 characters, as Python's encoding of a name demands before any lookup.
func asciiName(host string) (string, bool) {
	name := host
	if !isASCII(name) {
		var err error
		if name, err = idna.Lookup.ToASCII(name); err != nil {
			return "", false
		}
	}
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" || len(label) > 63 {
			return "", false
		}
	}
	return name, true
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (f *Fetcher) allowed(a netip.Addr) bool {
	if f.allow != nil {
		return f.allow(a)
	}
	return IsPublic(a)
}

// dialContext is the one place a connection is made: the host is resolved here, once, every address must be public,
// and the connection goes to one of those addresses, never to a name.
func (f *Fetcher) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, refuse("link_not_allowed")
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, refuse("link_not_allowed")
	}
	if f.dialPort != nil {
		port = f.dialPort(port)
	}
	var addresses []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addresses = []netip.Addr{a}
	} else if addresses, err = f.lookup(ctx, host); err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, refuse("link_not_allowed")
	}
	for _, a := range addresses {
		if !f.allowed(a) {
			return nil, refuse("link_not_allowed")
		}
	}
	dialer := &net.Dialer{Control: f.control}
	var last error
	for _, a := range addresses {
		conn, err := dialer.DialContext(ctx, "tcp", netip.AddrPortFrom(a.WithZone(""), uint16(port)).String())
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var refused *apierr.Error
		if errors.As(err, &refused) {
			return nil, refused
		}
		last = err
	}
	return nil, last
}

// control is checked by the socket itself, with the address it is about to connect to.
func (f *Fetcher) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !f.allowed(ap.Addr()) {
		return refuse("link_not_allowed")
	}
	return nil
}

// lookup is the host's addresses, given up when ctx is done: a resolver need not honour it.
func (f *Fetcher) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	resolve := f.resolve
	if resolve == nil {
		resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	type found struct {
		addresses []netip.Addr
		err       error
	}
	answer := make(chan found, 1)
	go func() {
		addresses, err := resolve(ctx, host)
		answer <- found{addresses, err}
	}()
	select {
	case r := <-answer:
		return r.addresses, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
