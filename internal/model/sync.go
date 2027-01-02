package model

// SyncDelay is a local status projection. It carries no operation content
// and is never used as an acknowledgement or sent in the sync protocol.
type SyncDelay struct {
	Direction string `json:"direction"`
	Source    string `json:"source,omitempty"`
	From      uint64 `json:"from,omitempty,string"`
	To        uint64 `json:"to,omitempty,string"`
	Reason    string `json:"reason"`
}
