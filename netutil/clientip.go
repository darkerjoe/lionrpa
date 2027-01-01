// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: netutil/clientip
// +----------------------------------------------------------------------
// Package netutil contains network security helpers shared by API servers.
package netutil

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// TrustedProxies is a set of networks permitted to supply forward headers.
type TrustedProxies []*net.IPNet

// ParseTrustedProxies parses IP addresses and CIDR ranges. An empty list
// means no proxy is trusted.
func ParseTrustedProxies(values []string) (TrustedProxies, error) {
	result := make(TrustedProxies, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			return nil, errors.New("netutil: trusted proxy entry must not be empty")
		}
		if strings.Contains(value, "/") {
			_, network, err := net.ParseCIDR(value)
			if err != nil {
				return nil, fmt.Errorf("netutil: invalid trusted proxy %q: %w", value, err)
			}
			result = append(result, network)
			continue
		}
		ip := net.ParseIP(value)
		if ip == nil {
			return nil, fmt.Errorf("netutil: invalid trusted proxy %q", value)
		}
		if ip.To4() != nil {
			result = append(result, &net.IPNet{IP: ip.To4(), Mask: net.CIDRMask(32, 32)})
		} else {
			result = append(result, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
		}
	}
	return result, nil
}

// Contains reports whether ip belongs to one of the trusted networks.
func (t TrustedProxies) Contains(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, network := range t {
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP returns the auditable client address. X-Forwarded-For is honored
// only when the immediate peer is a trusted proxy. Entries are examined from
// right to left so a client-supplied prefix cannot spoof the result.
func ClientIP(remoteAddr, forwardedFor string, trusted TrustedProxies) string {
	remoteIP := parseHostIP(remoteAddr)
	if remoteIP == nil {
		return hostPart(remoteAddr)
	}
	if !trusted.Contains(remoteIP) {
		return remoteIP.String()
	}
	forwarded := strings.Split(forwardedFor, ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		ip := parseHostIP(strings.TrimSpace(forwarded[i]))
		if ip == nil {
			return remoteIP.String()
		}
		if trusted.Contains(ip) {
			continue
		}
		return ip.String()
	}
	return remoteIP.String()
}

func parseHostIP(value string) net.IP {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		return net.ParseIP(strings.Trim(host, "[]"))
	}
	if ip := net.ParseIP(strings.Trim(value, "[]")); ip != nil {
		return ip
	}
	return nil
}

func hostPart(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(strings.TrimSpace(value), "[]")
}
