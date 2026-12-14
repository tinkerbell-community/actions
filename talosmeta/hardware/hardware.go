// Package hardware decodes the networking part of a Tinkerbell v1alpha2
// Hardware spec (tinkerbell.org/v1alpha2). Field names and JSON tags follow
// api/v1alpha2/tinkerbell/hardware.go in the Tinkerbell repository; every
// other part of the spec is ignored.
//
// It reads both shapes Tinkerbell has stored: upstream's, from Tinkerbell
// v0.29 on (an integer prefix, and the host name and an integer VLAN ID once
// per interface in ipam), and the fork's earlier one (string prefix and VLAN
// ID, and the host name and VLAN ID per address family).
package hardware

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Number is a numeric field that Tinkerbell has stored as a JSON number
// (upstream's shape) or as a string (the fork's earlier shape). It holds the
// decimal text, empty when unset.
type Number string

// UnmarshalJSON accepts a JSON number, a JSON string or null.
func (n *Number) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) {
		*n = ""

		return nil
	}

	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}

		*n = Number(s)

		return nil
	}

	var num json.Number
	if err := json.Unmarshal(data, &num); err != nil {
		return fmt.Errorf("expected a number or a string, got %s", data)
	}

	*n = Number(num.String())

	return nil
}

// Spec is the subset of HardwareSpec this action reads.
type Spec struct {
	// NetworkInterfaces maps a lower case MAC address to the configuration of
	// the interface that carries it.
	NetworkInterfaces map[string]NetworkInterface `json:"networkInterfaces,omitempty"`
}

// NetworkInterface is the configuration of one network interface.
type NetworkInterface struct {
	IPAM *IPAM `json:"ipam,omitempty"`
}

// IPAM holds the addresses Tinkerbell manages for an interface.
type IPAM struct {
	// Hostname and VLANID apply to every address of the interface (upstream's
	// shape). The per-family fields of IP are the fork's earlier shape, read
	// only when these are unset.
	Hostname string `json:"hostname,omitempty"`
	VLANID   Number `json:"vlanID,omitempty"`
	IPv4     *IP    `json:"ipv4,omitempty"`
	IPv6     *IP    `json:"ipv6,omitempty"`
}

// HostnameFor returns the host name served with ip: the interface's, else the
// one ip carries in the earlier shape.
func (i *IPAM) HostnameFor(ip *IP) string {
	if i != nil && strings.TrimSpace(i.Hostname) != "" {
		return i.Hostname
	}

	if ip == nil {
		return ""
	}

	return ip.Hostname
}

// VLANFor returns the VLAN ID that carries ip: the interface's, else the one
// ip carries in the earlier shape.
func (i *IPAM) VLANFor(ip *IP) Number {
	if i != nil && strings.TrimSpace(string(i.VLANID)) != "" {
		return i.VLANID
	}

	if ip == nil {
		return ""
	}

	return ip.VLANID
}

// IP is the address of one family and the network settings served with it.
type IP struct {
	Address               string                 `json:"address,omitempty"`
	ClasslessStaticRoutes []ClasslessStaticRoute `json:"classlessStaticRoutes,omitempty"`
	DomainSearchList      []string               `json:"domainSearchList,omitempty"`
	Gateway               string                 `json:"gateway,omitempty"`
	Nameservers           []string               `json:"nameservers,omitempty"`
	NTPServers            []string               `json:"ntpServers,omitempty"`
	Prefix                Number                 `json:"prefix,omitempty"`
	// Hostname and VLANID are the fork's earlier, per-family shape; see
	// IPAM.HostnameFor and IPAM.VLANFor.
	Hostname string `json:"hostname,omitempty"`
	VLANID   Number `json:"vlanID,omitempty"`
}

// ClasslessStaticRoute is a route served with DHCP option 121, or alongside
// DHCPv6 for IPv6.
type ClasslessStaticRoute struct {
	DestinationDescriptor string `json:"destinationDescriptor"`
	Router                string `json:"router"`
}

// Parse decodes a v1alpha2 Hardware spec, or any JSON object holding its
// networkInterfaces, and lower cases the MAC addresses.
func Parse(raw []byte) (*Spec, error) {
	var probe struct {
		Spec
		// Interfaces is the v1alpha1 list, decoded only to recognise it.
		Interfaces json.RawMessage `json:"interfaces"`
	}

	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("decoding Hardware spec: %w", err)
	}

	if len(probe.NetworkInterfaces) == 0 {
		if len(probe.Interfaces) > 0 {
			return nil, errors.New("the Hardware spec has the v1alpha1 interfaces list; talosmeta reads the v1alpha2 networkInterfaces map")
		}

		return nil, errors.New("the Hardware spec has no networkInterfaces")
	}

	spec := &Spec{NetworkInterfaces: make(map[string]NetworkInterface, len(probe.NetworkInterfaces))}

	for mac, iface := range probe.NetworkInterfaces {
		key := strings.ToLower(strings.TrimSpace(mac))
		if _, duplicate := spec.NetworkInterfaces[key]; duplicate {
			return nil, fmt.Errorf("networkInterfaces lists MAC %s more than once", key)
		}

		spec.NetworkInterfaces[key] = iface
	}

	return spec, nil
}
