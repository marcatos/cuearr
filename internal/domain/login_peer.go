package domain

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// NormalizeTrustedProxies checks a CIDR list. A bare IP is stored as /32 or /128.
// An empty list means forwarded headers are ignored.
func NormalizeTrustedProxies(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(item); err != nil {
			ip := net.ParseIP(item)
			if ip == nil {
				return nil, fmt.Errorf("trusted proxy %q is not a CIDR", item)
			}
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			item = ip.String() + "/" + strconv.Itoa(bits)
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// LoginPeer is the address counted by the login lock.
// Forwarded headers count only when the TCP peer is inside trustedCIDRs.
// X-Forwarded-For is read from the right, skipping other trusted addresses.
// X-Real-IP is used when that chain is empty.
func LoginPeer(remoteHost, forwardedFor, realIP string, trustedCIDRs []string) string {
	host := hostIP(remoteHost)
	if host == "" || !ipInCIDRs(host, trustedCIDRs) {
		if host != "" {
			return host
		}
		return remoteHost
	}
	parts := strings.Split(forwardedFor, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := hostIP(parts[i])
		if ip == "" || ipInCIDRs(ip, trustedCIDRs) {
			continue
		}
		return ip
	}
	if ip := hostIP(realIP); ip != "" {
		return ip
	}
	return host
}

func hostIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if ip := net.ParseIP(raw); ip != nil {
		return canonicalIP(ip)
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	return canonicalIP(ip)
}

func canonicalIP(ip net.IP) string {
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}

func ipInCIDRs(ipText string, cidrs []string) bool {
	ip := net.ParseIP(ipText)
	if ip == nil {
		return false
	}
	ip = net.ParseIP(canonicalIP(ip))
	for _, cidr := range cidrs {
		_, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil || network == nil {
			continue
		}
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
