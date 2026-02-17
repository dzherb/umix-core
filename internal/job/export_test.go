package job

import "time"

func SetTimeout(d *Dispatcher, t time.Duration) {
	d.timeout = t
}
