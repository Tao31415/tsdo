package tui

import "os"

const banner = `████████╗███████╗██████╗  ██████╗ 
╚══██╔══╝██╔════╝██╔══██╗██╔═══██╗
   ██║   ███████╗██║  ██║██║   ██║
   ██║   ╚════██║██║  ██║██║   ██║
   ██║   ███████║██████╔╝╚██████╔╝
   ╚═╝   ╚══════╝╚═════╝  ╚═════╝`

// bannerEnabled lets users disable the startup banner with TSDO_BANNER=0.
func bannerEnabled() bool {
	return os.Getenv("TSDO_BANNER") != "0"
}

const bannerWidth = 38
