package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultLocalPort = 8420
	DefaultSyncPort  = 8421
	DefaultInterval  = 5 * time.Second
)

type Config struct {
	StateDir           string
	Hostname           string
	LocalPort          int
	SyncPort           int
	SyncInterval       time.Duration
	DERPMapURL         string
	DiscoveryInterface string
	Verbose            bool
	Lang               string
}

func Default() Config {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	cfg := Config{
		StateDir:           filepath.Join(dir, "tsdo"),
		LocalPort:          DefaultLocalPort,
		SyncPort:           DefaultSyncPort,
		SyncInterval:       DefaultInterval,
		DERPMapURL:         os.Getenv("TSDO_TAILCAT_DERP_MAP_URL"),
		DiscoveryInterface: os.Getenv("TSDO_MDNS_INTERFACE"),
	}
	if v := os.Getenv("TSDO_STATE_DIR"); v != "" {
		cfg.StateDir = v
	}
	if v := os.Getenv("TSDO_LOCAL_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &cfg.LocalPort)
	}
	if v := os.Getenv("TSDO_SYNC_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &cfg.SyncPort)
	}
	if v := os.Getenv("TSDO_SYNC_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.SyncInterval = d
		}
	}
	host := os.Getenv("TSDO_HOSTNAME")
	if host == "" {
		h, _ := os.Hostname()
		host = "tsdo-" + sanitize(h)
	}
	cfg.Hostname = host
	cfg.Lang = os.Getenv("TSDO_LANG")
	return cfg
}

// sanitize turns an arbitrary machine hostname into a short device label.
func sanitize(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == '.' || r == ' ':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "node"
	}
	if len(out) > 55 {
		out = out[:55]
	}
	return out
}

func (c Config) LocalURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", c.LocalPort)
}

func (c Config) EnsureDirs() error {
	for _, d := range []string{
		c.StateDir,
		filepath.Join(c.StateDir, "ops"),
		filepath.Join(c.StateDir, "logs"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
