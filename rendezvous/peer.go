package rendezvous

import "time"

type startupRegistration struct {
	ready    chan struct{}
	deadline time.Time
}

type Peer struct {
	startup     *startupRegistration
	Uid         string     `json:"_id"`
	ID          string     `json:"id"`
	IP          string     `json:"ip"`
	UUID        string     `json:"uuid"`
	PK          []byte     `json:"pk"`
	User        string     `json:"user"`
	Disabled    bool       `json:"disabled"`
	LastRegTime *time.Time `json:"last_reg_time"`
}
