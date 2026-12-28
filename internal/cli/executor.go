package cli

import (
	"io"
	"net/http"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/link"
)

type executor struct {
	name, token string
	cfg         *config.Config
	policy      config.NodePolicy
	current     func() *config.Config
	diagnostics io.Writer
	http        *http.Client
}

func loadExecutor(name string, diagnostics io.Writer) (*executor, error) {
	path, state, err := resolvePaths()
	if err != nil {
		return nil, err
	}
	log := &serialLog{out: diagnostics}
	source, err := config.NewSource(path, log)
	if err != nil {
		return nil, err
	}
	cfg := source.Current()
	policy, ok := cfg.Nodes[name]
	if !ok {
		return nil, userError("node is not in the configuration")
	}
	token, err := readToken(state, nodeCommand, name)
	if err != nil {
		return nil, err
	}
	return &executor{name: name, token: token, cfg: cfg, policy: policy, current: source.Current, diagnostics: log, http: newHTTPClient()}, nil
}

func (e *executor) link() *link.Coordinator {
	return link.New(e.coordinatorURL(), e.token, e.name, e.http)
}
