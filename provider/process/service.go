package process

import (
	"fmt"

	"github.com/LucasAVasco/falcula/colorgen"
	"github.com/LucasAVasco/falcula/process"
	"github.com/LucasAVasco/falcula/provider/adapter"
	"github.com/LucasAVasco/falcula/provider/base"
	"github.com/LucasAVasco/falcula/service/iface"
)

// ServiceOpts is the options for a process service
type ServiceOpts struct {
	base.ServiceOpts `lua:",inline"`
	Cwd              *string `lua:"cwd"` // Working directory for the commands. Overrides ProviderOpts.Cwd; overridden by Command.Dir if set
}

// Service represents a process service
type Service struct {
	*base.Service
	cwd        string
	prepareCmd *Command
	mainCmd    *Command
}

// NewService creates a process service directly without creating a Provider. If config.Color is nil, a new color is assigned
func NewService(config *base.ServiceConfig, prepareCmd *Command, mainCmd *Command, opts *ServiceOpts) *Service {
	cfg := *config
	if cfg.Color == nil {
		cfg.Color = colorgen.Next()
	}

	var baseOpts *base.ServiceOpts
	var cwd string
	if opts != nil {
		baseOpts = &opts.ServiceOpts
		if opts.Cwd != nil {
			cwd = *opts.Cwd
		}
	}

	return &Service{
		Service:    base.NewService(&cfg, baseOpts),
		cwd:        cwd,
		prepareCmd: prepareCmd,
		mainCmd:    mainCmd,
	}
}

func (s *Service) Prepare(callback iface.OnExitCallback) (iface.Step, error) {
	step, err := s.runCommand(s.prepareCmd, callback)
	if err != nil {
		return nil, fmt.Errorf("error running 'Prepare' command: %w", err)
	}
	return step, nil
}

func (s *Service) Start(callback iface.OnExitCallback) (iface.Step, error) {
	step, err := s.runCommand(s.mainCmd, callback)
	if err != nil {
		return nil, fmt.Errorf("error starting main command: %w", err)
	}
	return step, nil
}

// runCommand starts the command and returns a step that waits for it. If the command is nil, calls the callback immediately and returns
// no step
func (s *Service) runCommand(command *Command, callback iface.OnExitCallback) (iface.Step, error) {
	if command == nil {
		callback(&iface.ExitInfo{}, nil)
		return nil, nil
	}

	dir := s.cwd
	if command.Dir != "" {
		dir = command.Dir
	}

	procOpts := s.NewProcessOptions()
	procOpts.Dir = dir
	procOpts.Shell = command.Shell
	procOpts.OnExit = func(info *process.ExitInfo) { callback(info, nil) }

	proc, err := process.New(procOpts, command.Command[0], command.Command[1:]...)
	if err != nil {
		return nil, err
	}

	return adapter.ProcessToStep(proc), nil
}
