package cliparser

import (
	"errors"
	"fmt"
	"maps"
	"strings"
)

// ErrHelpRequested is returned by Parse when -h or --help is passed before '--'
var ErrHelpRequested = errors.New("help requested")

// Result holds the parsed command line arguments
type Result struct {
	Command       []string       // Matched subcommand path (empty slice if root command)
	Flags         map[string]any // Resolved flag values (including defaults), keyed by long flag name
	Positional    []any          // Typed positional arguments in order
	PositionalMap map[string]any // Typed positional arguments keyed by PositionalSpec.Name
	Raw           []string       // Original raw arguments passed to the task
	HelpText      string         // Populated when ErrHelpRequested is returned
}

// Parse parses rawArgs according to the command specification. `cmdName` is used in help output (e.g. "falcula run deploy")
func (c *CommandSpec) Parse(cmdName string, rawArgs []string) (*Result, error) {
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("invalid CLI specification: %w", err)
	}

	activeCmd := c
	cmdPath := make([]string, 0)
	effectiveFlags := make(map[string]*FlagSpec, len(c.Flags))
	maps.Copy(effectiveFlags, c.Flags)

	shortToLong := buildShortMap(effectiveFlags)

	flagValues := make(map[string]any)
	flagSet := make(map[string]bool)
	rawPositional := make([]string, 0)

	applyFlagValue := func(longName string, spec *FlagSpec, rawVal string) error {
		t := spec.EffectiveType()
		if t == TypeStringSlice {
			parsed, err := parseScalarValue(rawVal, TypeString, spec.Choices, spec.compiledRegex)
			if err != nil {
				return fmt.Errorf("flag '--%s': %w", longName, err)
			}
			existing, _ := flagValues[longName].([]string)
			flagValues[longName] = append(existing, parsed.(string))
			flagSet[longName] = true
			return nil
		}

		parsed, err := parseScalarValue(rawVal, t, spec.Choices, spec.compiledRegex)
		if err != nil {
			return fmt.Errorf("flag '--%s': %w", longName, err)
		}
		flagValues[longName] = parsed
		flagSet[longName] = true
		return nil
	}

	endOfFlags := false
	for i := 0; i < len(rawArgs); i++ {
		tok := rawArgs[i]

		if endOfFlags {
			rawPositional = append(rawPositional, tok)
			continue
		}

		if tok == "--" {
			endOfFlags = true
			continue
		}

		if tok == "-h" || tok == "--help" {
			fullPath := cmdName
			if len(cmdPath) > 0 {
				fullPath += " " + strings.Join(cmdPath, " ")
			}
			return &Result{
				Command:  cmdPath,
				Raw:      append([]string(nil), rawArgs...),
				HelpText: activeCmd.FormatHelp(fullPath, effectiveFlags),
			}, ErrHelpRequested
		}

		// Long flag: --name or --name=value
		if strings.HasPrefix(tok, "--") {
			body := tok[2:]
			name, val, hasEq := strings.Cut(body, "=")
			spec, ok := effectiveFlags[name]
			if !ok {
				return nil, fmt.Errorf("unknown flag '--%s'", name)
			}

			if spec.EffectiveType() == TypeBool {
				if hasEq {
					if err := applyFlagValue(name, spec, val); err != nil {
						return nil, err
					}
				} else {
					flagValues[name] = true
					flagSet[name] = true
				}
				continue
			}

			if !hasEq {
				if i+1 >= len(rawArgs) {
					return nil, fmt.Errorf("flag '--%s' requires a value", name)
				}
				i++
				val = rawArgs[i]
			}
			if err := applyFlagValue(name, spec, val); err != nil {
				return nil, err
			}
			continue
		}

		// Short flag(s): -t, -t=val, -t val, or bundled -vf / -vt val
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			body := tok[1:]
			// Single short flag with '=': -t=val
			if len(body) >= 2 && body[1] == '=' {
				short := body[:1]
				val := body[2:]
				longName, ok := shortToLong[short]
				if !ok {
					return nil, fmt.Errorf("unknown flag '-%s'", short)
				}
				if err := applyFlagValue(longName, effectiveFlags[longName], val); err != nil {
					return nil, err
				}
				continue
			}

			for j := 0; j < len(body); j++ {
				short := body[j : j+1]
				if short == "h" {
					fullPath := cmdName
					if len(cmdPath) > 0 {
						fullPath += " " + strings.Join(cmdPath, " ")
					}
					return &Result{
						Command:  cmdPath,
						Raw:      append([]string(nil), rawArgs...),
						HelpText: activeCmd.FormatHelp(fullPath, effectiveFlags),
					}, ErrHelpRequested
				}

				longName, ok := shortToLong[short]
				if !ok {
					return nil, fmt.Errorf("unknown flag '-%s'", short)
				}
				spec := effectiveFlags[longName]
				if spec.EffectiveType() == TypeBool {
					flagValues[longName] = true
					flagSet[longName] = true
					continue
				}

				// Non-bool short flag consumes rest of token or next arg
				var val string
				if j+1 < len(body) {
					val = body[j+1:]
				} else {
					if i+1 >= len(rawArgs) {
						return nil, fmt.Errorf("flag '-%s' (--%s) requires a value", short, longName)
					}
					i++
					val = rawArgs[i]
				}
				if err := applyFlagValue(longName, spec, val); err != nil {
					return nil, err
				}
				break
			}
			continue
		}

		// Subcommand match (only before any positional argument has been consumed)
		if len(rawPositional) == 0 && len(activeCmd.Subcommands) > 0 {
			if sub, ok := activeCmd.Subcommands[tok]; ok {
				cmdPath = append(cmdPath, tok)
				activeCmd = sub
				maps.Copy(effectiveFlags, sub.Flags)
				shortToLong = buildShortMap(effectiveFlags)
				continue
			}
		}

		rawPositional = append(rawPositional, tok)
	}

	// Apply defaults & check required flags
	for name, spec := range effectiveFlags {
		if flagSet[name] {
			continue
		}
		if spec.Default != nil {
			val, err := convertDefault(spec.Default, spec.EffectiveType(), spec.Choices, spec.compiledRegex)
			if err != nil {
				return nil, fmt.Errorf("flag '--%s': %w", name, err)
			}
			flagValues[name] = val
		} else if spec.Required {
			return nil, fmt.Errorf("required flag '--%s' was not provided", name)
		} else if spec.EffectiveType() == TypeBool {
			flagValues[name] = false
		} else if spec.EffectiveType() == TypeStringSlice {
			flagValues[name] = []string{}
		}
	}

	// Parse positional arguments
	positional := make([]any, 0, len(rawPositional))
	positionalMap := make(map[string]any, len(activeCmd.Positional))

	if len(activeCmd.Positional) == 0 {
		if len(rawPositional) > 0 {
			if len(activeCmd.Subcommands) > 0 {
				return nil, fmt.Errorf("unknown subcommand %q", rawPositional[0])
			}
			return nil, fmt.Errorf("unexpected positional argument %q", rawPositional[0])
		}
	} else {
		idx := 0
		for _, spec := range activeCmd.Positional {
			t := spec.EffectiveType()
			if spec.Variadic {
				if idx >= len(rawPositional) {
					if spec.Default != nil {
						defVals, err := convertVariadicDefault(spec.Default, t, spec.Choices, spec.compiledRegex)
						if err != nil {
							return nil, fmt.Errorf("positional argument '%s': %w", spec.Name, err)
						}
						positional = append(positional, defVals...)
						positionalMap[spec.Name] = defVals
					} else if spec.Required {
						return nil, fmt.Errorf("missing required positional argument '%s'", spec.Name)
					} else {
						positionalMap[spec.Name] = []any{}
					}
				} else {
					vals := make([]any, 0, len(rawPositional)-idx)
					for ; idx < len(rawPositional); idx++ {
						v, err := parseScalarValue(rawPositional[idx], t, spec.Choices, spec.compiledRegex)
						if err != nil {
							return nil, fmt.Errorf("positional argument '%s': %w", spec.Name, err)
						}
						vals = append(vals, v)
						positional = append(positional, v)
					}
					positionalMap[spec.Name] = vals
				}
				continue
			}

			if idx < len(rawPositional) {
				v, err := parseScalarValue(rawPositional[idx], t, spec.Choices, spec.compiledRegex)
				if err != nil {
					return nil, fmt.Errorf("positional argument '%s': %w", spec.Name, err)
				}
				positional = append(positional, v)
				positionalMap[spec.Name] = v
				idx++
			} else if spec.Default != nil {
				v, err := convertDefault(spec.Default, t, spec.Choices, spec.compiledRegex)
				if err != nil {
					return nil, fmt.Errorf("positional argument '%s': %w", spec.Name, err)
				}
				positional = append(positional, v)
				positionalMap[spec.Name] = v
			} else if spec.Required {
				return nil, fmt.Errorf("missing required positional argument '%s'", spec.Name)
			}
		}

		if idx < len(rawPositional) {
			return nil, fmt.Errorf("unexpected positional argument %q", rawPositional[idx])
		}
	}

	return &Result{
		Command:       cmdPath,
		Flags:         flagValues,
		Positional:    positional,
		PositionalMap: positionalMap,
		Raw:           append([]string(nil), rawArgs...),
	}, nil
}

func buildShortMap(flags map[string]*FlagSpec) map[string]string {
	m := make(map[string]string, len(flags))
	for longName, spec := range flags {
		if spec != nil && spec.Short != "" {
			m[spec.Short] = longName
		}
	}
	return m
}
