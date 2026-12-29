package netx

import (
	"context"
	"net/http"
	"os"
	"os/user"
	"runtime"
	"strings"

	"tsdo/internal/model"
)

const Transport = "local"

type Peer struct {
	Hostname string   `json:"hostname"`
	DNSName  string   `json:"dns_name"`
	IPs      []string `json:"ips"`
	Online   bool     `json:"online"`
}

// Net is the peer discovery and HTTP transport required by the sync engine.
type Net interface {
	Peers(ctx context.Context) ([]Peer, error)
	HTTPClient() *http.Client
}

func CurrentNodeInfo(hostname string) model.NodeInfo {
	return model.NodeInfo{
		Hostname: hostname,
		Platform: runtime.GOOS,
		Username: localUsername(),
	}
}

func localUsername() string {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	if name == "" {
		name = os.Getenv("USER")
	}
	if name == "" {
		name = os.Getenv("USERNAME")
	}
	// Windows reports DOMAIN\user; keep just the user part for display.
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	return name
}
