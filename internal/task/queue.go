package task

import (
	"net/url"
	"strings"
)

// QueueNames maps logical names (low, default, ...) to Asynq queues.
// A colon delimits the namespace even if the configured prefix omits it.
type QueueNames struct{ prefix string }

func NewQueueNames(keyPrefix string) QueueNames {
	if keyPrefix != "" && !strings.HasSuffix(keyPrefix, ":") {
		keyPrefix += ":"
	}
	return QueueNames{prefix: keyPrefix}
}

// Physical escapes the logical part so e.g. "a:" + "b:low" and
// "a:b:" + "low" cannot address the same queue.
func (q QueueNames) Physical(name string) string {
	return q.prefix + url.QueryEscape(name)
}

// Logical also rejects other projects in the shared Asynq queue catalog,
// including nested prefixes and prefixed queues when ours is empty.
func (q QueueNames) Logical(physical string) (string, bool) {
	suffix, ok := strings.CutPrefix(physical, q.prefix)
	if !ok || suffix == "" || strings.Contains(suffix, ":") {
		return "", false
	}
	name, err := url.QueryUnescape(suffix)
	if err != nil || q.Physical(name) != physical {
		return "", false
	}
	return name, true
}
