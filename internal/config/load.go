package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

const (
	defaultPayloadBytes = 1_048_576
	defaultSplit        = 8
	defaultParkedRuns   = 3
	defaultUncharged    = 100
	defaultPreemptions  = 3
)

var (
	errRequired = errors.New("config: models, queues, nodes and producers are required")
	errListen   = errors.New("config: listen must be an address and a port number")
	errLoopback = errors.New("config: listen is not a loopback address")
	errClass    = errors.New("config: privacy names an unknown class")
)

// Load parses config.json, applying the spec's defaults, and refuses an
// invalid value or a key it does not know: a default would take its place.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &InvalidError{Problem: "config.json cannot be read", cause: fmt.Errorf("config: %w", err)}
	}

	var raw rawConfig

	err = decodeStrict(data, &raw)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	config, err := build(&raw, filepath.Dir(path))
	if err != nil {
		return nil, &InvalidError{Problem: err.Error(), cause: err}
	}

	return config, nil
}

func build(raw *rawConfig, configDir string) (*Config, error) {
	if raw.Models == nil || raw.Queues == nil || raw.Nodes == nil || raw.Producers == nil {
		return nil, errRequired
	}

	if invalid := checkRequiredFields(raw); invalid != nil {
		return nil, invalid
	}

	config := &Config{
		Models:                make(map[string]ModelPin, len(raw.Models)),
		Nodes:                 make(map[string]NodePolicy, len(raw.Nodes)),
		Queues:                make(map[string]QueuePolicy, len(raw.Queues)),
		Profiles:              make(map[string]TaskProfile, len(raw.Profiles)),
		Producers:             raw.Producers,
		MaxPayloadBytes:       orDefault(raw.MaxPayloadBytes, defaultPayloadBytes),
		MaxSplit:              orDefault(raw.MaxSplit, defaultSplit),
		MaxParkedRuns:         orDefault(raw.MaxParkedRuns, defaultParkedRuns),
		SplitAfterPreemptions: orDefault(raw.SplitAfterPreemptions, defaultPreemptions),
		MaxUnchargedRequeues:  orDefault(raw.MaxUnchargedRequeues, defaultUncharged),
	}

	err := fill(config, raw, configDir)
	if err != nil {
		return nil, err
	}

	if err := checkLimits(config); err != nil {
		return nil, err
	}

	return config, checkRoutes(config)
}

func fill(config *Config, raw *rawConfig, configDir string) error {
	err := listen(config, orDefault(raw.Listen, "127.0.0.1:8765"))
	if err != nil {
		return err
	}

	err = fillClasses(config, raw.Privacy)
	if err != nil {
		return err
	}

	for name, model := range raw.Models {
		config.Models[name] = ModelPin{
			Name: name, NumCtx: *model.NumCtx, KeepAlive: *model.KeepAlive, ColdGB: *model.ColdGB, WarmGB: *model.WarmGB,
		}
	}

	for name := range raw.Nodes {
		node := raw.Nodes[name]

		config.Nodes[name], err = parseNode(name, &node)
		if err != nil {
			return err
		}
	}

	for name := range raw.Queues {
		queue := raw.Queues[name]

		config.Queues[name], err = parseQueue(name, &queue)
		if err != nil {
			return err
		}
	}

	for name := range raw.Profiles {
		profile := raw.Profiles[name]

		config.Profiles[name], err = parseProfile(name, &profile, configDir)
		if err != nil {
			return err
		}
	}

	return fillRunners(config, raw.Runners)
}

// fillClasses replaces the defaults of each class the instance overrides.
func fillClasses(config *Config, overrides map[string]rawClass) error {
	config.Privacy, config.Trust = defaultClasses()

	for class, override := range overrides {
		if _, known := config.Privacy[class]; !known {
			return fmt.Errorf("%w: %q", errClass, class)
		}

		config.Privacy[class], config.Trust[class] = override.Executors, override.Trust
	}

	return nil
}

// listen reads the bind address. Tokens travel in plaintext; only a
// loopback bind keeps them on the host.
func listen(config *Config, address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return errListen
	}

	if !loopback(host) {
		return errLoopback
	}

	config.ListenHost = host

	config.ListenPort, err = strconv.Atoi(port)
	if err != nil {
		return errListen
	}

	return nil
}
