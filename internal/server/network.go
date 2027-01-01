package server

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
)

// NetworkAddress represents a single reachable IPv4 interface address for LAN/iPad access.
type NetworkAddress struct {
	IP          string `json:"ip"`
	Iface       string `json:"iface"`
	Kind        string `json:"kind"` // "lan" | "vpn" | "virtual"
	URL         string `json:"url"`
	McpURL      string `json:"mcpUrl"`
	SseURL      string `json:"sseUrl"`
	Recommended bool   `json:"recommended"`
}

// NetworkInfo summarizes LAN/iPad reachability, MCP endpoints, and firewall instructions.
type NetworkInfo struct {
	BindHost        string           `json:"bindHost"`
	LanEnabled      bool             `json:"lanEnabled"`
	Port            int              `json:"port"`
	Hostname        string           `json:"hostname"`
	PrimaryIP       string           `json:"primaryIp"`
	PrimaryURL      string           `json:"primaryUrl"`
	PrimaryMcpURL   string           `json:"primaryMcpUrl"`
	PrimarySseURL   string           `json:"primarySseUrl"`
	LocalURL        string           `json:"localUrl"`
	TokenRequired   bool             `json:"tokenRequired"`
	Addresses             []NetworkAddress `json:"addresses"`
	FirewallCommand       string           `json:"firewallCommand"`
	FirewallStatus        string           `json:"firewallStatus"`        // "allowed" | "not_configured" | "unknown"
	FirewallCanAutoEnable bool             `json:"firewallCanAutoEnable"`
}

type scoredAddr struct {
	addr  NetworkAddress
	score int
}

// DiscoverLAN inspects active IPv4 network interfaces and ranks physical LAN NICs ahead of VPN/virtual adapters.
func DiscoverLAN(bindHost string, port int, tokenRequired bool) NetworkInfo {
	bh := strings.TrimSpace(bindHost)
	if bh == "" {
		bh = "0.0.0.0"
	}
	lanEnabled := bh != "127.0.0.1" && strings.ToLower(bh) != "localhost" && bh != "::1"
	hostname, _ := os.Hostname()
	localURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	info := NetworkInfo{
		BindHost:        bh,
		LanEnabled:      lanEnabled,
		Port:            port,
		Hostname:        hostname,
		LocalURL:        localURL,
		TokenRequired:   tokenRequired,
		Addresses:       []NetworkAddress{},
		FirewallCommand: firewallCommandForOS(runtime.GOOS, port),
	}

	if !lanEnabled {
		info.FirewallStatus = "unknown"
		info.PrimaryURL = localURL
		info.PrimaryMcpURL = localURL + "/mcp"
		info.PrimarySseURL = localURL + "/sse"
		return info
	}

	info.FirewallStatus, info.FirewallCanAutoEnable = CheckFirewallStatus(port)

	ifaces, err := net.Interfaces()
	if err != nil {
		info.PrimaryURL = localURL
		info.PrimaryMcpURL = localURL + "/mcp"
		info.PrimarySseURL = localURL + "/sse"
		return info
	}

	var candidates []ifaceCandidate
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, aErr := iface.Addrs()
		if aErr != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.IsUnspecified() {
				continue
			}
			candidates = append(candidates, ifaceCandidate{
				iface: iface.Name,
				ip:    ip4.String(),
			})
		}
	}

	ranked := RankNetworkCandidates(candidates, port)
	if len(ranked) > 0 {
		info.Addresses = ranked
		info.PrimaryIP = ranked[0].IP
		info.PrimaryURL = ranked[0].URL
		info.PrimaryMcpURL = ranked[0].McpURL
		info.PrimarySseURL = ranked[0].SseURL
	} else {
		info.PrimaryURL = localURL
		info.PrimaryMcpURL = localURL + "/mcp"
		info.PrimarySseURL = localURL + "/sse"
	}

	return info
}

type ifaceCandidate struct {
	iface string
	ip    string
}

// RankNetworkCandidates classifies and sorts IPv4 interface candidates so real LAN interfaces rank first.
func RankNetworkCandidates(candidates []ifaceCandidate, port int) []NetworkAddress {
	scored := make([]scoredAddr, 0, len(candidates))
	seenIP := map[string]bool{}
	for _, c := range candidates {
		ip := net.ParseIP(c.ip).To4()
		if ip == nil || seenIP[ip.String()] {
			continue
		}
		seenIP[ip.String()] = true
		kind, sc := classifyInterface(c.iface, ip)
		url := fmt.Sprintf("http://%s:%d", ip.String(), port)
		scored = append(scored, scoredAddr{
			addr: NetworkAddress{
				IP:     ip.String(),
				Iface:  c.iface,
				Kind:   kind,
				URL:    url,
				McpURL: url + "/mcp",
				SseURL: url + "/sse",
			},
			score: sc,
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].addr.IP < scored[j].addr.IP
	})
	out := make([]NetworkAddress, len(scored))
	for i, s := range scored {
		a := s.addr
		if i == 0 {
			a.Recommended = true
		}
		out[i] = a
	}
	return out
}

func classifyInterface(name string, ip net.IP) (string, int) {
	low := strings.ToLower(name)
	isVirtual := strings.Contains(low, "vethernet") ||
		strings.Contains(low, "wsl") ||
		strings.Contains(low, "hyper-v") ||
		strings.Contains(low, "docker") ||
		strings.Contains(low, "vmware") ||
		strings.Contains(low, "vmnet") ||
		strings.Contains(low, "virtualbox") ||
		strings.Contains(low, "vbox") ||
		strings.Contains(low, "br-") ||
		strings.Contains(low, "virbr")

	isVPN := strings.Contains(low, "radmin") ||
		strings.Contains(low, "tailscale") ||
		strings.Contains(low, "wireguard") ||
		strings.Contains(low, "wg") ||
		strings.Contains(low, "zerotier") ||
		strings.Contains(low, "hamachi") ||
		strings.Contains(low, "tun") ||
		strings.Contains(low, "tap") ||
		strings.Contains(low, "utun") ||
		strings.Contains(low, "vpn")

	isRFC1918 := isPrivateRFC1918(ip)
	isCGNAT := ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127

	if isVirtual {
		return "virtual", 10
	}
	if isVPN || isCGNAT {
		return "vpn", 40
	}

	score := 60
	if isRFC1918 {
		score += 40
	}
	if strings.Contains(low, "wi-fi") || strings.Contains(low, "wifi") || strings.Contains(low, "wlan") ||
		strings.Contains(low, "ethernet") || strings.HasPrefix(low, "eth") || strings.HasPrefix(low, "en") {
		score += 20
	}
	if ip[0] == 192 && ip[1] == 168 {
		score += 5
	} else if ip[0] == 10 {
		score += 4
	}
	return "lan", score
}

func isPrivateRFC1918(ip net.IP) bool {
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	return false
}

func firewallCommandForOS(goos string, port int) string {
	switch goos {
	case "windows":
		return fmt.Sprintf(`New-NetFirewallRule -DisplayName "WT-TAC LAN (TCP %d)" -Direction Inbound -Protocol TCP -LocalPort %d -Profile Private -Action Allow`, port, port)
	case "linux":
		return fmt.Sprintf("sudo ufw allow %d/tcp", port)
	case "darwin":
		return darwinFirewallCommand()
	default:
		return fmt.Sprintf("Allow inbound TCP port %d on your local/private network", port)
	}
}
