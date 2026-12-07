// Package netguard rejects URLs that would make the platform fetch private,
// loopback or link-local addresses (SSRF).
package netguard

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"go-api/internal/studio/joberr"
)

const maxPublicURLLength = 2048

// Validator implements port.URLValidator.
type Validator struct{}

func NewValidator() Validator { return Validator{} }

func (Validator) Validate(ctx context.Context, rawURL string) error {
	return validate(ctx, rawURL)
}

// ValidatePublicHTTPURL rejects non-http(s) schemes and private/loopback hosts.
// Errors are *joberr.ClassifiedError: DNS failures are retryable, the rest permanent.
func ValidatePublicHTTPURL(raw string) error {
	return validate(context.Background(), raw)
}

func validate(ctx context.Context, raw string) error {
	if raw == "" {
		return joberr.Permanent("SSRF_INVALID_URL", "url is required")
	}
	if len(raw) > maxPublicURLLength {
		return joberr.Permanent("SSRF_URL_TOO_LONG", fmt.Sprintf("url exceeds %d characters", maxPublicURLLength))
	}
	u, err := url.Parse(raw)
	if err != nil {
		return joberr.Permanent("SSRF_INVALID_URL", fmt.Sprintf("invalid url: %v", err))
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return joberr.Permanent("SSRF_BAD_SCHEME", fmt.Sprintf("unsupported url scheme %q", u.Scheme))
	}
	host := u.Hostname()
	if host == "" {
		return joberr.Permanent("SSRF_NO_HOST", "url host is required")
	}
	if strings.EqualFold(host, "169.254.169.254") {
		return joberr.Permanent("SSRF_BLOCKED_IP", "url host resolves to a blocked address")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return joberr.Permanent("SSRF_BLOCKED_IP", "url host resolves to a blocked address")
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return joberr.Retryable("SSRF_DNS", fmt.Sprintf("dns lookup failed for %s: %v", host, err))
	}
	if len(addrs) == 0 {
		return joberr.Permanent("SSRF_DNS", fmt.Sprintf("dns lookup returned no addresses for %s", host))
	}
	for _, ip := range addrs {
		if isBlockedIP(ip) {
			return joberr.Permanent("SSRF_BLOCKED_IP", "url host resolves to a blocked address")
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}
