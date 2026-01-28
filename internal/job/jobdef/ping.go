package jobdef

import "umix/internal/job"

type Ping struct {
	OK bool `json:"ok"`
}

func (p *Ping) Key() job.Key {
	return "health.ping"
}
