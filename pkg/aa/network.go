// apparmor.d - Full set of apparmor profiles
// Copyright (C) 2021-2024 Alexandre Pujol <alexandre@pujol.io>
// SPDX-License-Identifier: GPL-2.0-only

package aa

import (
	"cmp"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

const NETWORK Kind = "network"

var networkAccessBits = map[string]AccessMask{
	"create":   1 << 0,
	"bind":     1 << 1,
	"listen":   1 << 2,
	"accept":   1 << 3,
	"connect":  1 << 4,
	"shutdown": 1 << 5,
	"getattr":  1 << 6,
	"setattr":  1 << 7,
	"getopt":   1 << 8,
	"setopt":   1 << 9,
	"send":     1 << 10,
	"receive":  1 << 11,
	"r":        1 << 12,
	"w":        1 << 13,
	"rw":       1 << 14,
}

func init() {
	requirements[NETWORK] = requirement{
		"access": []string{
			"create", "bind", "listen", "accept", "connect", "shutdown",
			"getattr", "setattr", "getopt", "setopt", "send", "receive",
			"r", "w", "rw",
		},
		"domains": []string{
			"unix", "inet", "ax25", "ipx", "appletalk", "netrom", "bridge",
			"atmpvc", "x25", "inet6", "rose", "netbeui", "security", "key",
			"netlink", "packet", "ash", "econet", "atmsvc", "rds", "sna", "irda",
			"pppox", "wanpipe", "llc", "ib", "mpls", "can", "tipc", "bluetooth",
			"iucv", "rxrpc", "isdn", "phonet", "ieee802154", "caif", "alg",
			"nfc", "vsock", "kcm", "qipcrtr", "smc", "xdp", "mctp", "unspec",
		},
		"type": []string{
			"stream", "dgram", "seqpacket", "rdm", "raw", "packet",
		},
		"protocol": []string{"tcp", "udp", "icmp"},
		"local-only": []string{
			"create", "bind", "listen", "getattr", "setattr", "getopt", "setopt", "shutdown",
		},
	}
}

type LocalAddress struct {
	IP   string
	Port string
}

func newLocalAddress(rule rule) (LocalAddress, error) {
	return LocalAddress{
		IP:   rule.GetValuesAsString("ip"),
		Port: rule.GetValuesAsString("port"),
	}, nil
}

func newLocalAddressFromLog(log map[string]string) LocalAddress {
	return LocalAddress{
		IP:   cmp.Or(log["laddr"], log["saddr"]),
		Port: cmp.Or(log["lport"], log["src"]),
	}
}

// validatePortRange validates a port or port range string.
func validatePortRange(port string) error {
	if port == "" {
		return nil
	}
	if strings.Contains(port, "-") {
		parts := strings.SplitN(port, "-", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid port range: %s", port)
		}
		start, err1 := strconv.Atoi(parts[0])
		end, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("invalid port range: %s", port)
		}
		if start < 0 || start > 65535 || end < 0 || end > 65535 {
			return fmt.Errorf("invalid port range: %s", port)
		}
		if start > end {
			return fmt.Errorf("invalid port range: %s", port)
		}
		return nil
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 0 || p > 65535 {
		return fmt.Errorf("invalid port: %s", port)
	}
	return nil
}

func (r LocalAddress) Validate() error {
	if r.IP != "" && r.IP != "none" && net.ParseIP(r.IP) == nil {
		return fmt.Errorf("invalid IP address: %s", r.IP)
	}
	return validatePortRange(r.Port)
}

func (r LocalAddress) Compare(other LocalAddress) int {
	if res := compare(r.IP, other.IP); res != 0 {
		return res
	}
	return compare(r.Port, other.Port)
}

type PeerAddress struct {
	IP   string
	Port string
	Src  string
}

func newPeerAddress(rule rule) (PeerAddress, error) {
	return PeerAddress{
		IP:   rule.GetValues("peer").GetValuesAsString("ip"),
		Port: rule.GetValues("peer").GetValuesAsString("port"),
	}, nil
}

func newPeerAddressFromLog(log map[string]string) PeerAddress {
	return PeerAddress{
		IP:   cmp.Or(log["faddr"], log["daddr"]),
		Port: cmp.Or(log["fport"], log["dest"]),
		Src:  log["saddr"],
	}
}

func (r PeerAddress) Validate() error {
	if r.IP != "" && r.IP != "none" && net.ParseIP(r.IP) == nil {
		return fmt.Errorf("invalid IP address: %s", r.IP)
	}
	return validatePortRange(r.Port)
}

func (r PeerAddress) Compare(other PeerAddress) int {
	if res := compare(r.IP, other.IP); res != 0 {
		return res
	}
	if res := compare(r.Port, other.Port); res != 0 {
		return res
	}
	return compare(r.Src, other.Src)
}

type Network struct {
	Base
	Qualifier
	LocalAddress
	PeerAddress
	Access   AccessMask
	Domain   string
	Type     string
	Protocol string
}

func newNetwork(q Qualifier, rule rule) (Rule, error) {
	var accesses []string
	nType, protocol, domain := "", "", ""

	// Classify each token as access, domain, type, or protocol
	allowedMapKeys := map[string]bool{"ip": true, "port": true, "peer": true, "type": true}
	for _, token := range rule.GetSlice() {
		switch {
		case slices.Contains(requirements[NETWORK]["access"], token):
			accesses = append(accesses, token)
		case slices.Contains(requirements[NETWORK]["domains"], token):
			domain = token
		case slices.Contains(requirements[NETWORK]["type"], token):
			nType = token
		case slices.Contains(requirements[NETWORK]["protocol"], token):
			protocol = token
		case allowedMapKeys[token]:
			// Map key tokens (ip, port, peer, type) are handled separately
		default:
			return nil, fmt.Errorf("unrecognized network token: %s", token)
		}
	}

	localAdress, err := newLocalAddress(rule)
	if err != nil {
		return nil, err
	}
	peerAddress, err := newPeerAddress(rule)
	if err != nil {
		return nil, err
	}
	accessMask, err := toAccessMask(NETWORK, accesses)
	if err != nil {
		return nil, err
	}
	return &Network{
		Base:         newBase(rule),
		Qualifier:    q,
		LocalAddress: localAdress,
		PeerAddress:  peerAddress,
		Access:       accessMask,
		Domain:       domain,
		Type:         nType,
		Protocol:     protocol,
	}, rule.ValidateMapKeys([]string{"ip", "port", "peer", "type"})
}

func newNetworkFromLog(log map[string]string) Rule {
	r := &Network{
		Base:         newBaseFromLog(log),
		Qualifier:    newQualifierFromLog(log),
		LocalAddress: newLocalAddressFromLog(log),
		PeerAddress:  newPeerAddressFromLog(log),
		Access:       Must(toAccess(NETWORK, requestedFromLog(log))),
		Domain:       log["family"],
		Type:         log["sock_type"],
		Protocol:     log["protocol"],
	}
	// A raw socket has no port: the kernel logs its protocol as local port.
	if r.Type == "raw" {
		r.LocalAddress.Port, r.PeerAddress.Port = "", ""
	}
	return r
}

func (r *Network) mergeKey(b *strings.Builder) {
	writeQualifierKey(b, r.Qualifier)
	b.WriteString(r.Domain)
	b.WriteByte(0)
	b.WriteString(r.Type)
	b.WriteByte(0)
	b.WriteString(r.Protocol)
}

func (r *Network) Kind() Kind {
	return NETWORK
}

func (r *Network) AccessStrings() []string {
	return r.Access.Strings(NETWORK)
}

func (r *Network) Constraint() Constraint {
	return BlockRule
}

func (r *Network) String() string {
	return renderTemplate(r.Kind(), r)
}

func (r *Network) Validate() error {
	if err := validateAccess(r.Kind(), r.Access); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if err := validateValues(r.Kind(), "domains", []string{r.Domain}); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if err := validateValues(r.Kind(), "type", []string{r.Type}); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if err := validateValues(r.Kind(), "protocol", []string{r.Protocol}); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if err := r.LocalAddress.Validate(); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if err := r.PeerAddress.Validate(); err != nil {
		return fmt.Errorf("%s: %w", r, err)
	}
	if r.PeerAddress.IP != "" || r.PeerAddress.Port != "" || r.Src != "" {
		if r.Access != 0 && allLocalOnly(r.Access, NETWORK) {
			return fmt.Errorf("peer modifier not allowed with local-only access types in network rule")
		}
	}
	return nil
}

func (r *Network) Compare(other Rule) int {
	o, _ := other.(*Network)
	if res := compare(r.Domain, o.Domain); res != 0 {
		return res
	}
	if res := compareAccessMask(r.Access, o.Access, NETWORK); res != 0 {
		return res
	}
	if res := compare(r.Type, o.Type); res != 0 {
		return res
	}
	if res := compare(r.Protocol, o.Protocol); res != 0 {
		return res
	}
	if res := r.LocalAddress.Compare(o.LocalAddress); res != 0 {
		return res
	}
	if res := r.PeerAddress.Compare(o.PeerAddress); res != 0 {
		return res
	}
	return r.Qualifier.Compare(o.Qualifier)
}

// Merge merges the access of two rules on the same socket. A rule without
// access allows all access, it is never merged.
func (r *Network) Merge(other Rule) bool {
	o, _ := other.(*Network)
	if !r.Equal(o.Qualifier) || r.Access == 0 || o.Access == 0 ||
		r.Domain != o.Domain || r.Type != o.Type || r.Protocol != o.Protocol ||
		r.LocalAddress != o.LocalAddress || r.PeerAddress != o.PeerAddress {
		return false
	}
	r.Access |= o.Access
	return r.Base.merge(o.Base)
}

func (r *Network) Lengths() []int {
	return []int{
		r.getLenAudit(),
		r.getLenAccess(),
		length("", r.Domain),
		length("", r.Type),
		length("", r.Protocol),
	}
}

func (r *Network) setPaddings(max []int) {
	r.Paddings = append(r.Qualifier.setPaddings(max[:2]), setPaddings(
		max[2:], []string{"", "", ""},
		[]any{r.Domain, r.Type, r.Protocol})...,
	)
}
