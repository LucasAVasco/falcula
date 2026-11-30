package cliparser

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// FormatHelp returns a formatted help string for the command (including inherited flags, subcommands, positionals, and examples)
func (c *CommandSpec) FormatHelp(cmdPath string, effectiveFlags map[string]*FlagSpec) string {
	var b strings.Builder

	if c.Description != "" {
		b.WriteString(c.Description)
		b.WriteString("\n\n")
	}

	// Usage line
	b.WriteString("Usage:\n  ")
	b.WriteString(cmdPath)
	if len(c.Subcommands) > 0 {
		b.WriteString(" [command]")
	}
	if len(effectiveFlags) > 0 {
		b.WriteString(" [flags]")
	}
	for _, pos := range c.Positional {
		name := pos.Name
		if pos.Variadic {
			name += "..."
		}
		if pos.Required && pos.Default == nil {
			b.WriteString(" <" + name + ">")
		} else {
			b.WriteString(" [" + name + "]")
		}
	}
	b.WriteString("\n")

	// Subcommands
	if len(c.Subcommands) > 0 {
		b.WriteString("\nAvailable Commands:\n")
		for _, name := range slices.Sorted(maps.Keys(c.Subcommands)) {
			sub := c.Subcommands[name]
			if sub != nil && sub.Description != "" {
				fmt.Fprintf(&b, "  %-16s %s\n", name, sub.Description)
			} else {
				fmt.Fprintf(&b, "  %s\n", name)
			}
		}
	}

	// Positional arguments
	if len(c.Positional) > 0 {
		b.WriteString("\nArguments:\n")
		for _, pos := range c.Positional {
			meta := formatMeta(pos.EffectiveType(), pos.Required && pos.Default == nil, pos.Default, pos.Choices, pos.Regex)
			desc := pos.Description
			if meta != "" {
				if desc != "" {
					desc += " "
				}
				desc += meta
			}
			fmt.Fprintf(&b, "  %-16s %s\n", pos.Name, desc)
		}
	}

	// Flags
	b.WriteString("\nFlags:\n")
	for _, name := range slices.Sorted(maps.Keys(effectiveFlags)) {
		flag := effectiveFlags[name]
		label := "    --" + name
		if flag.Short != "" {
			label = fmt.Sprintf("-%s, --%s", flag.Short, name)
		}
		if t := flag.EffectiveType(); t != TypeBool {
			label += " " + string(t)
		}

		meta := formatMeta("", flag.Required && flag.Default == nil, flag.Default, flag.Choices, flag.Regex)
		desc := flag.Description
		if meta != "" {
			if desc != "" {
				desc += " "
			}
			desc += meta
		}
		if desc != "" {
			fmt.Fprintf(&b, "  %-24s %s\n", label, desc)
		} else {
			fmt.Fprintf(&b, "  %s\n", label)
		}
	}
	fmt.Fprintf(&b, "  %-24s %s\n", "-h, --help", "Show help for this command")

	// Examples
	if len(c.Examples) > 0 {
		b.WriteString("\nExamples:\n")
		for _, ex := range c.Examples {
			b.WriteString("  " + ex + "\n")
		}
	}

	return b.String()
}

func formatMeta(valType ValueType, required bool, def any, choices []string, pattern string) string {
	var parts []string
	if valType != "" {
		parts = append(parts, string(valType))
	}
	if required {
		parts = append(parts, "required")
	}
	if def != nil {
		parts = append(parts, fmt.Sprintf("default: %v", def))
	}
	if len(choices) > 0 {
		parts = append(parts, "choices: "+strings.Join(choices, "|"))
	}
	if pattern != "" {
		parts = append(parts, "regex: "+pattern)
	}
	if len(parts) == 0 {
		return ""
	}
	return "(" + strings.Join(parts, ", ") + ")"
}
