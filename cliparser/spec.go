// Package cliparser implements a declarative YAML-configured command line parser, help formatter, and shell completer for Falcula tasks.
package cliparser

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ValueType is the supported type of a flag or positional argument
type ValueType string

const (
	TypeString      ValueType = "string"
	TypeInt         ValueType = "int"
	TypeFloat       ValueType = "float"
	TypeBool        ValueType = "bool"
	TypeStringSlice ValueType = "string[]"
)

// FlagSpec defines a CLI flag (e.g. -t, --tmpdir, --tmpdir=/tmp)
type FlagSpec struct {
	Short       string    `yaml:"short"`       // Single-character short flag without '-' (e.g. "t")
	Description string    `yaml:"description"` // Shown in --help and shell completions
	Type        ValueType `yaml:"type"`        // "string" (default), "int", "float", "bool", "string[]"
	Default     any       `yaml:"default"`     // Default value when flag is not provided
	Required    bool      `yaml:"required"`    // If true and not provided (and no default), parsing fails
	Regex       string    `yaml:"regex"`       // Optional Go regexp pattern validated against raw string value
	Choices     []string  `yaml:"choices"`     // Optional allowed values (also offered in shell completion)

	compiledRegex *regexp.Regexp
}

// EffectiveType returns the flag's type, defaulting to TypeString when omitted
func (f *FlagSpec) EffectiveType() ValueType {
	if f.Type == "" {
		return TypeString
	}
	return f.Type
}

// PositionalSpec defines a positional argument
type PositionalSpec struct {
	Name        string    `yaml:"name"`        // Argument name (required, used in positional_map and --help)
	Description string    `yaml:"description"` // Shown in --help
	Type        ValueType `yaml:"type"`        // "string" (default), "int", "float", "bool"
	Default     any       `yaml:"default"`     // Default value when omitted
	Required    bool      `yaml:"required"`    // If true and not provided, parsing fails
	Variadic    bool      `yaml:"variadic"`    // Only allowed on the last positional arg; collects remaining args as slice
	Regex       string    `yaml:"regex"`       // Optional Go regexp pattern
	Choices     []string  `yaml:"choices"`     // Optional allowed values (also offered in shell completion)

	compiledRegex *regexp.Regexp
}

// EffectiveType returns the positional arg's type, defaulting to TypeString when omitted
func (p *PositionalSpec) EffectiveType() ValueType {
	if p.Type == "" {
		return TypeString
	}
	return p.Type
}

// CommandSpec defines a command or sub-command recursively
type CommandSpec struct {
	Description string                  `yaml:"description"`
	Examples    []string                `yaml:"examples"`
	Flags       map[string]*FlagSpec    `yaml:"flags"`
	Positional  []*PositionalSpec       `yaml:"positional"`
	Subcommands map[string]*CommandSpec `yaml:"subcommands"`
}

func isValidScalarType(t ValueType) bool {
	switch t {
	case TypeString, TypeInt, TypeFloat, TypeBool:
		return true
	default:
		return false
	}
}

func isValidShortFlag(s string) bool {
	if len(s) != 1 {
		return false
	}
	b := s[0]
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// Validate checks the command specification (and all subcommands recursively) and compiles regex patterns
func (c *CommandSpec) Validate() error {
	if c == nil {
		return nil
	}

	shortSeen := make(map[string]string, len(c.Flags))
	for name, flag := range c.Flags {
		if name == "" {
			return fmt.Errorf("flag name must not be empty")
		}
		if name == "help" {
			return fmt.Errorf("flag '--help' is reserved")
		}
		if strings.HasPrefix(name, "-") || strings.ContainsAny(name, " \t\n=") {
			return fmt.Errorf("invalid flag name '%s'", name)
		}
		if flag == nil {
			flag = &FlagSpec{}
			c.Flags[name] = flag
		}

		t := flag.EffectiveType()
		if !isValidScalarType(t) && t != TypeStringSlice {
			return fmt.Errorf("flag '--%s': invalid type '%s' (valid: string, int, float, bool, string[])", name, t)
		}

		if flag.Short != "" {
			if !isValidShortFlag(flag.Short) {
				return fmt.Errorf("flag '--%s': short flag '%s' must be a single alphanumeric character", name, flag.Short)
			}
			if flag.Short == "h" {
				return fmt.Errorf("flag '--%s': short flag '-h' is reserved for help", name)
			}
			if prev, exists := shortSeen[flag.Short]; exists {
				return fmt.Errorf("short flag '-%s' is used by both '--%s' and '--%s'", flag.Short, prev, name)
			}
			shortSeen[flag.Short] = name
		}

		if flag.Regex != "" {
			re, err := regexp.Compile(flag.Regex)
			if err != nil {
				return fmt.Errorf("flag '--%s': invalid regex '%s': %w", name, flag.Regex, err)
			}
			flag.compiledRegex = re
		}

		if flag.Default != nil {
			if _, err := convertDefault(flag.Default, t, flag.Choices, flag.compiledRegex); err != nil {
				return fmt.Errorf("flag '--%s': invalid default value: %w", name, err)
			}
		}
	}

	seenPos := make(map[string]struct{}, len(c.Positional))
	optionalSeen := false
	for i, pos := range c.Positional {
		if pos == nil {
			return fmt.Errorf("positional argument %d must not be empty", i+1)
		}
		if pos.Name == "" {
			return fmt.Errorf("positional argument %d must have a name", i+1)
		}
		if _, dup := seenPos[pos.Name]; dup {
			return fmt.Errorf("duplicate positional argument name '%s'", pos.Name)
		}
		seenPos[pos.Name] = struct{}{}

		t := pos.EffectiveType()
		if !isValidScalarType(t) {
			return fmt.Errorf("positional argument '%s': invalid type '%s' (valid: string, int, float, bool)", pos.Name, t)
		}

		if pos.Variadic && i != len(c.Positional)-1 {
			return fmt.Errorf("positional argument '%s': only the last positional argument can be variadic", pos.Name)
		}

		isOptional := !pos.Required || pos.Default != nil
		if isOptional {
			optionalSeen = true
		} else if optionalSeen {
			return fmt.Errorf("positional argument '%s': required positional argument cannot follow an optional one", pos.Name)
		}

		if pos.Regex != "" {
			re, err := regexp.Compile(pos.Regex)
			if err != nil {
				return fmt.Errorf("positional argument '%s': invalid regex '%s': %w", pos.Name, pos.Regex, err)
			}
			pos.compiledRegex = re
		}

		if pos.Default != nil {
			expectedType := t
			if pos.Variadic {
				expectedType = TypeStringSlice
			}
			if pos.Variadic {
				if _, err := convertVariadicDefault(pos.Default, t, pos.Choices, pos.compiledRegex); err != nil {
					return fmt.Errorf("positional argument '%s': invalid default value: %w", pos.Name, err)
				}
			} else if _, err := convertDefault(pos.Default, expectedType, pos.Choices, pos.compiledRegex); err != nil {
				return fmt.Errorf("positional argument '%s': invalid default value: %w", pos.Name, err)
			}
		}
	}

	for subName, sub := range c.Subcommands {
		if subName == "" || strings.HasPrefix(subName, "-") || strings.ContainsAny(subName, " \t\n") {
			return fmt.Errorf("invalid subcommand name '%s'", subName)
		}
		if sub == nil {
			sub = &CommandSpec{}
			c.Subcommands[subName] = sub
		}
		if err := sub.Validate(); err != nil {
			return fmt.Errorf("subcommand '%s': %w", subName, err)
		}
	}

	return nil
}

// parseScalarValue converts and validates a single raw string value against type, choices, and regex
func parseScalarValue(raw string, t ValueType, choices []string, re *regexp.Regexp) (any, error) {
	if len(choices) > 0 && !slices.Contains(choices, raw) {
		return nil, fmt.Errorf("value %q must be one of: %s", raw, strings.Join(choices, ", "))
	}
	if re != nil && !re.MatchString(raw) {
		return nil, fmt.Errorf("value %q does not match pattern %q", raw, re.String())
	}

	switch t {
	case TypeString:
		return raw, nil
	case TypeInt:
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected an integer, got %q", raw)
		}
		return v, nil
	case TypeFloat:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("expected a number, got %q", raw)
		}
		return v, nil
	case TypeBool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("expected a boolean (true/false), got %q", raw)
		}
		return v, nil
	default:
		return nil, fmt.Errorf("unsupported type %q", t)
	}
}

func formatScalarForValidation(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func convertDefault(def any, t ValueType, choices []string, re *regexp.Regexp) (any, error) {
	if t == TypeStringSlice {
		switch v := def.(type) {
		case []any:
			out := make([]string, 0, len(v))
			for _, item := range v {
				s, err := parseScalarValue(formatScalarForValidation(item), TypeString, choices, re)
				if err != nil {
					return nil, err
				}
				out = append(out, s.(string))
			}
			return out, nil
		case []string:
			out := make([]string, 0, len(v))
			for _, item := range v {
				s, err := parseScalarValue(item, TypeString, choices, re)
				if err != nil {
					return nil, err
				}
				out = append(out, s.(string))
			}
			return out, nil
		default:
			return nil, fmt.Errorf("expected a list of strings for type string[], got %T", def)
		}
	}

	return parseScalarValue(formatScalarForValidation(def), t, choices, re)
}

func convertVariadicDefault(def any, elemType ValueType, choices []string, re *regexp.Regexp) ([]any, error) {
	switch v := def.(type) {
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			parsed, err := parseScalarValue(formatScalarForValidation(item), elemType, choices, re)
			if err != nil {
				return nil, err
			}
			out = append(out, parsed)
		}
		return out, nil
	case []string:
		out := make([]any, 0, len(v))
		for _, item := range v {
			parsed, err := parseScalarValue(item, elemType, choices, re)
			if err != nil {
				return nil, err
			}
			out = append(out, parsed)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected a list for variadic positional default, got %T", def)
	}
}
