// Package process implements a service and provider for system process services
package process

import (
	"github.com/LucasAVasco/falcula/provider/base"
)

// Command command to run
type Command struct {
	Dir     string   // Working directory. If empty, the service/provider working directory (or current working directory) will be used
	Shell   bool     // true to run the command in a shell
	Command []string // Command and its arguments
}

// ProviderOpts is the options for a process provider
type ProviderOpts struct {
	base.ProviderOpts `lua:",inline"`
	Cwd               string `lua:"cwd"` // Working directory for the commands. Overridden by ServiceOpts.Cwd and Command.Dir if set
}

// ProviderConfig is the configuration for a process provider.
//
// The base provider configuration will be replaced by the provider options provided in the `Opts` field, so you should not use
// `ProviderConfig.Opts` directly
type ProviderConfig struct {
	base.ProviderConfig
	Opts ProviderOpts // Overrides the base provider options
}

// Provider is a provider to generate process services
type Provider struct {
	*base.Provider
	cwd        string
	prepareCmd *Command
	mainCmd    *Command
}

// New creates a new process provider. Generates the steps from the commands. If the command is nil, the step will do nothing (you can
// disable a step by setting the command to nil)
func New(config *ProviderConfig, prepareCmd *Command, mainCmd *Command) *Provider {
	config.ProviderConfig.Opts = config.Opts.ProviderOpts

	return &Provider{
		Provider:   base.NewProvider(&config.ProviderConfig),
		cwd:        config.Opts.Cwd,
		prepareCmd: prepareCmd,
		mainCmd:    mainCmd,
	}
}

func (p *Provider) NewService(opts *ServiceOpts) *Service {
	var baseOpts *base.ServiceOpts
	cwd := p.cwd
	if opts != nil {
		baseOpts = &opts.ServiceOpts
		if opts.Cwd != nil && *opts.Cwd != "" {
			cwd = *opts.Cwd
		}
	}

	return &Service{
		Service:    p.Provider.NewService("", baseOpts),
		cwd:        cwd,
		prepareCmd: p.prepareCmd,
		mainCmd:    p.mainCmd,
	}
}
