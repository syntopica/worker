package config

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Source is the live configuration: reloaded when config.json changes on
// disk.
//
// An invalid new file is refused with one fixed line on Log and the last
// good configuration stays in force. The listen address is read once at
// startup: changing it still needs a restart.
type Source struct {
	path   string
	log    io.Writer
	mutex  sync.Mutex
	config *Config
	stamp  stamp
}

type stamp struct {
	modified time.Time
	size     int64
}

// NewSource loads path and watches it. The file is stamped before it is read,
// so a change in between is loaded by the next Current.
func NewSource(path string, log io.Writer) (*Source, error) {
	source := &Source{path: path, log: log}
	source.stamp, _ = source.read()

	var err error

	source.config, err = Load(path)
	if err != nil {
		return nil, err
	}

	return source, nil
}

// Current is the configuration in force now.
func (s *Source) Current() *Config {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	now, readable := s.read()
	if !readable || now == s.stamp {
		return s.config
	}

	s.stamp = now

	loaded, err := Load(s.path)
	if err != nil {
		_, _ = fmt.Fprintln(s.log, "worker: config reload refused")

		return s.config
	}

	s.config = loaded

	return s.config
}

func (s *Source) read() (stamp, bool) {
	info, err := os.Stat(s.path)
	if err != nil {
		return stamp{}, false
	}

	return stamp{modified: info.ModTime(), size: info.Size()}, true
}
