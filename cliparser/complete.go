package cliparser

import (
	"maps"
	"slices"
	"strings"
)

// Complete returns shell completion candidates (with optional "\t<description>" suffixes supported by Cobra) for the next argument.
// `allowFileComp` is true when the shell should fall back to file completion (e.g. for a flag or positional without choices).
func (c *CommandSpec) Complete(typed []string, toComplete string) (candidates []string, allowFileComp bool) {
	if c == nil {
		return nil, true
	}

	activeCmd := c
	effectiveFlags := make(map[string]*FlagSpec, len(c.Flags))
	maps.Copy(effectiveFlags, c.Flags)
	shortToLong := buildShortMap(effectiveFlags)

	endOfFlags := false
	positionalCount := 0
	var expectingFlagValue *FlagSpec

	for i := 0; i < len(typed); i++ {
		tok := typed[i]

		if expectingFlagValue != nil {
			expectingFlagValue = nil
			continue
		}

		if endOfFlags {
			positionalCount++
			continue
		}

		if tok == "--" {
			endOfFlags = true
			continue
		}

		if strings.HasPrefix(tok, "--") {
			name, _, hasEq := strings.Cut(tok[2:], "=")
			if spec, ok := effectiveFlags[name]; ok && !hasEq && spec.EffectiveType() != TypeBool {
				expectingFlagValue = spec
			}
			continue
		}

		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			body := tok[1:]
			if len(body) >= 2 && body[1] == '=' {
				continue
			}
			lastShort := body[len(body)-1:]
			if longName, ok := shortToLong[lastShort]; ok {
				if spec := effectiveFlags[longName]; spec.EffectiveType() != TypeBool && len(body) == 1 {
					expectingFlagValue = spec
				}
			}
			continue
		}

		if positionalCount == 0 && len(activeCmd.Subcommands) > 0 {
			if sub, ok := activeCmd.Subcommands[tok]; ok {
				activeCmd = sub
				maps.Copy(effectiveFlags, sub.Flags)
				shortToLong = buildShortMap(effectiveFlags)
				continue
			}
		}

		positionalCount++
	}

	// 1. Completing the value of a preceding flag (e.g. `--env <TAB>` or `-e <TAB>`)
	if expectingFlagValue != nil {
		return completeChoices(expectingFlagValue.Choices, "", toComplete)
	}

	// 2. Completing a flag or `--flag=value` (only before `--`)
	if !endOfFlags && strings.HasPrefix(toComplete, "-") {
		if strings.HasPrefix(toComplete, "--") {
			if name, partialVal, hasEq := strings.Cut(toComplete[2:], "="); hasEq {
				if spec, ok := effectiveFlags[name]; ok {
					return completeChoices(spec.Choices, "--"+name+"=", partialVal)
				}
				return nil, false
			}
		}

		return completeFlags(effectiveFlags, toComplete), false
	}

	// 3. Completing subcommands (before `--` and before any positional args)
	if !endOfFlags && positionalCount == 0 && len(activeCmd.Subcommands) > 0 {
		for _, name := range slices.Sorted(maps.Keys(activeCmd.Subcommands)) {
			if strings.HasPrefix(name, toComplete) {
				cand := name
				if sub := activeCmd.Subcommands[name]; sub != nil && sub.Description != "" {
					cand += "\t" + sub.Description
				}
				candidates = append(candidates, cand)
			}
		}
	}

	// 4. Completing positional argument choices
	if len(activeCmd.Positional) > 0 {
		posIdx := positionalCount
		if posIdx >= len(activeCmd.Positional) {
			if last := activeCmd.Positional[len(activeCmd.Positional)-1]; last.Variadic {
				posIdx = len(activeCmd.Positional) - 1
			}
		}
		if posIdx < len(activeCmd.Positional) {
			pos := activeCmd.Positional[posIdx]
			if len(pos.Choices) > 0 {
				for _, ch := range pos.Choices {
					if strings.HasPrefix(ch, toComplete) {
						cand := ch
						if pos.Description != "" {
							cand += "\t" + pos.Description
						}
						candidates = append(candidates, cand)
					}
				}
			} else if len(candidates) == 0 {
				return nil, true
			}
		}
	}

	return candidates, len(candidates) == 0
}

func completeChoices(choices []string, prefix, partial string) ([]string, bool) {
	if len(choices) == 0 {
		return nil, true
	}
	var out []string
	for _, ch := range choices {
		if strings.HasPrefix(ch, partial) {
			out = append(out, prefix+ch)
		}
	}
	slices.Sort(out)
	return out, false
}

func completeFlags(flags map[string]*FlagSpec, toComplete string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(flags)) {
		flag := flags[name]
		longFlag := "--" + name
		if strings.HasPrefix(longFlag, toComplete) {
			cand := longFlag
			if flag != nil && flag.Description != "" {
				cand += "\t" + flag.Description
			}
			out = append(out, cand)
		}
		if flag != nil && flag.Short != "" && !strings.HasPrefix(toComplete, "--") {
			shortFlag := "-" + flag.Short
			if strings.HasPrefix(shortFlag, toComplete) {
				cand := shortFlag
				if flag.Description != "" {
					cand += "\t" + flag.Description
				}
				out = append(out, cand)
			}
		}
	}
	if strings.HasPrefix("--help", toComplete) {
		out = append(out, "--help\tShow help for this command")
	}
	if !strings.HasPrefix(toComplete, "--") && strings.HasPrefix("-h", toComplete) {
		out = append(out, "-h\tShow help for this command")
	}
	return out
}

// MenuCommandPaths returns sorted subcommand paths (e.g. [["db", "migrate"], ["down"], ["up"]]) for display in the TUI arguments menu
func (c *CommandSpec) MenuCommandPaths() [][]string {
	if c == nil || len(c.Subcommands) == 0 {
		return nil
	}

	var paths [][]string
	var walk func(cmd *CommandSpec, prefix []string)
	walk = func(cmd *CommandSpec, prefix []string) {
		for _, name := range slices.Sorted(maps.Keys(cmd.Subcommands)) {
			sub := cmd.Subcommands[name]
			next := append(slices.Clone(prefix), name)
			if sub == nil || len(sub.Subcommands) == 0 {
				paths = append(paths, next)
			} else {
				walk(sub, next)
			}
		}
	}
	walk(c, nil)
	return paths
}
