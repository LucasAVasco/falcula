// Package modprocess is a module that provides functions and classes for working with system processes
package modprocess

import (
	"fmt"

	"github.com/LucasAVasco/falcula/lua/luaclass"
	"github.com/LucasAVasco/falcula/lua/luadata"
	"github.com/LucasAVasco/falcula/lua/luaerror"
	"github.com/LucasAVasco/falcula/lua/luapath"
	"github.com/LucasAVasco/falcula/lua/luatable"
	"github.com/LucasAVasco/falcula/lua/maplua"
	"github.com/LucasAVasco/falcula/lua/modules/base"
	provbase "github.com/LucasAVasco/falcula/provider/base"
	"github.com/LucasAVasco/falcula/provider/process"

	lua "github.com/yuin/gopher-lua"
)

// Loader is a module that provides functions and classes for working with system processes
type Loader struct {
	base.BaseModule
}

func New() *Loader {
	return &Loader{}
}

func getProcessCommandFromLuaValue(value lua.LValue) (*process.Command, error) {
	command := process.Command{}

	switch value.Type() {
	case lua.LTNil:
		return nil, nil

	case lua.LTString:
		command.Shell = true
		command.Command = []string{value.String()}

	case lua.LTTable:
		value := value.(*lua.LTable)
		command.Shell = false
		command.Command = luatable.GetStringsFromLuaTableThatKeyIsNumber(value)

		if dir := value.RawGetString("dir"); dir != lua.LNil {
			if dir.Type() != lua.LTString {
				return nil, fmt.Errorf("the 'dir' field of the command must be a string, but got %s", dir.Type())
			}
			command.Dir = dir.String()
		}

	default:
		return nil, fmt.Errorf("invalid command type: %s", value.Type())
	}

	return &command, nil
}

func resolveCwd(L *lua.LState, cwd string) (string, error) {
	if cwd == "" {
		return "", nil
	}

	abs, err := luapath.GetAbs(L, cwd)
	if err != nil {
		return "", fmt.Errorf("error getting absolute path of cwd '%s': %w", cwd, err)
	}
	return abs, nil
}

func resolveProcessServiceOpts(L *lua.LState, opts *process.ServiceOpts) error {
	if err := base.ResolveServiceOpts(L, &opts.ServiceOpts); err != nil {
		return err
	}
	if opts.Cwd != nil && *opts.Cwd != "" {
		abs, err := resolveCwd(L, *opts.Cwd)
		if err != nil {
			return err
		}
		opts.Cwd = &abs
	}
	return nil
}

func (l *Loader) newDirectService(
	L *lua.LState,
	name string,
	prepareVal, mainVal lua.LValue,
	optsTable *lua.LTable,
) (*process.Service, error) {
	prepareCmd, err := getProcessCommandFromLuaValue(prepareVal)
	if err != nil {
		return nil, fmt.Errorf("error getting prepare command: %w", err)
	}

	mainCmd, err := getProcessCommandFromLuaValue(mainVal)
	if err != nil {
		return nil, fmt.Errorf("error getting main command: %w", err)
	}

	opts := process.ServiceOpts{}
	if optsTable != nil {
		if err := maplua.Unmarshal(optsTable, &opts); err != nil {
			return nil, fmt.Errorf("error getting service options: %w", err)
		}
		if err := resolveProcessServiceOpts(L, &opts); err != nil {
			return nil, err
		}
	}

	config := provbase.ServiceConfig{
		Multiplexer: l.Config.Runtime.Logger.GetServicesMultiplexer(),
		Name:        name,
	}
	return process.NewService(&config, prepareCmd, mainCmd, &opts), nil
}

func (l *Loader) Loader(L *lua.LState, name string, mod *lua.LTable) error {
	info := luaclass.Info{
		Name: "Provider",
		Constructor: func(L *lua.LState, newObj *lua.LTable) error {
			name := L.ToString(2)
			prepareCmd, err := getProcessCommandFromLuaValue(L.Get(3))
			if err != nil {
				return fmt.Errorf("error getting prepare command: %w", err)
			}

			mainCmd, err := getProcessCommandFromLuaValue(L.Get(4))
			if err != nil {
				return fmt.Errorf("error getting main command: %w", err)
			}

			// Provider configurations
			config := process.ProviderConfig{}
			config.Multiplexer = l.Config.Runtime.Logger.GetServicesMultiplexer()
			config.Name = name

			err = maplua.Unmarshal(L.OptTable(5, L.NewTable()), &config.Opts)
			if err != nil {
				return fmt.Errorf("error getting provider configuration: %w", err)
			}
			config.Opts.Cwd, err = resolveCwd(L, config.Opts.Cwd)
			if err != nil {
				return err
			}

			// Sets the provider in the instance
			provider := process.New(&config, prepareCmd, mainCmd)
			luaclass.SetAttribute(L, newObj, "_provider", provider)

			return nil
		},
		Methods: methods,
	}
	_, err := luaclass.Register(L, mod, &info)
	if err != nil {
		return fmt.Errorf("error registering class of '%s' module: %w", name, err)
	}

	L.SetFuncs(mod, map[string]lua.LGFunction{
		"new_service": func(L *lua.LState) int {
			svc, err := l.newDirectService(L, L.ToString(1), L.Get(2), L.Get(3), L.OptTable(4, L.NewTable()))
			if err != nil {
				return luaerror.Push(L, 1, err)
			}
			L.Push(luadata.NewUserData(L, svc))
			return 1
		},

		"new_service_list": func(L *lua.LState) int {
			argsList := L.CheckTable(1)
			services := L.NewTable()

			err := luatable.ForEach(argsList, func(_, value lua.LValue) error {
				argsTable, ok := value.(*lua.LTable)
				if !ok {
					return fmt.Errorf("the arguments of each service must be a table, but got %s", value.Type())
				}

				nameVal := argsTable.RawGetInt(1)
				if nameVal.Type() != lua.LTString {
					return fmt.Errorf("the service name must be a string, but got %s", nameVal.Type())
				}

				var optsTable *lua.LTable
				if rawOpts := argsTable.RawGetInt(4); rawOpts != lua.LNil {
					tbl, ok := rawOpts.(*lua.LTable)
					if !ok {
						return fmt.Errorf("the service options must be a table, but got %s", rawOpts.Type())
					}
					optsTable = tbl
				}

				svc, err := l.newDirectService(L, nameVal.String(), argsTable.RawGetInt(2), argsTable.RawGetInt(3), optsTable)
				if err != nil {
					return err
				}
				services.Append(luadata.NewUserData(L, svc))
				return nil
			})
			if err != nil {
				return luaerror.Push(L, 1, fmt.Errorf("error creating process services: %w", err))
			}

			L.Push(services)
			return 1
		},
	})

	return nil
}

// getProvider gets the process provider when called inside a method. Must not be used outside a method
func getProvider(L *lua.LState) *process.Provider {
	return luaclass.GetAttributeOf[*process.Provider](L, "_provider")
}

var methods = map[string]lua.LGFunction{
	"get_name": func(L *lua.LState) int {
		provider := getProvider(L)
		L.Push(lua.LString(provider.GetName()))
		return 1
	},

	"new_service": func(L *lua.LState) int {
		provider := getProvider(L)
		opts := process.ServiceOpts{}
		err := maplua.Unmarshal(L.OptTable(2, L.NewTable()), &opts)
		if err == nil {
			err = resolveProcessServiceOpts(L, &opts)
		}
		if err != nil {
			return luaerror.Push(L, 1, err)
		}
		L.Push(luadata.NewUserData(L, provider.NewService(&opts)))
		return 1
	},
}
