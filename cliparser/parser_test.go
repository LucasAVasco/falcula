package cliparser

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func sampleSpec() *CommandSpec {
	return &CommandSpec{
		Description: "Deploy services",
		Examples:    []string{"falcula run deploy -t /tmp staging"},
		Flags: map[string]*FlagSpec{
			"tmpdir": {
				Short:       "t",
				Type:        TypeString,
				Default:     "/tmp",
				Regex:       `^/`,
				Description: "Temporary directory",
			},
			"verbose": {
				Short:       "v",
				Type:        TypeBool,
				Default:     false,
				Description: "Verbose output",
			},
			"retries": {
				Short:   "r",
				Type:    TypeInt,
				Default: 3,
			},
			"ratio": {
				Type:    TypeFloat,
				Default: 0.5,
			},
			"tag": {
				Type:    TypeStringSlice,
				Regex:   `^[a-z0-9-]+$`,
				Choices: []string{"latest", "v1", "v2"},
			},
		},
		Positional: []*PositionalSpec{
			{
				Name:        "env",
				Type:        TypeString,
				Required:    true,
				Choices:     []string{"dev", "staging", "prod"},
				Description: "Target environment",
			},
			{
				Name:     "extra",
				Type:     TypeString,
				Variadic: true,
			},
		},
		Subcommands: map[string]*CommandSpec{
			"db": {
				Description: "Database operations",
				Subcommands: map[string]*CommandSpec{
					"migrate": {
						Description: "Run migrations",
						Flags: map[string]*FlagSpec{
							"dry-run": {
								Short:       "n",
								Type:        TypeBool,
								Default:     false,
								Description: "Dry run mode",
							},
						},
						Positional: []*PositionalSpec{
							{Name: "target", Type: TypeString, Default: "all"},
						},
					},
				},
			},
		},
	}
}

func TestParse_FlagsDefaultsTypesAndVariadicPositional(t *testing.T) {
	spec := sampleSpec()

	res, err := spec.Parse("falcula run deploy", []string{
		"-v", "-t", "/var/tmp", "--retries=5", "--ratio", "1.25", "--tag=v1", "--tag", "v2", "staging", "app1", "app2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Command) != 0 {
		t.Errorf("command = %v, want empty", res.Command)
	}
	if res.Flags["verbose"] != true || res.Flags["tmpdir"] != "/var/tmp" || res.Flags["retries"] != int64(5) || res.Flags["ratio"] != 1.25 {
		t.Errorf("unexpected flags: %#v", res.Flags)
	}
	if tags, _ := res.Flags["tag"].([]string); !slices.Equal(tags, []string{"v1", "v2"}) {
		t.Errorf("tags = %v, want [v1 v2]", tags)
	}
	if res.PositionalMap["env"] != "staging" {
		t.Errorf("env = %v, want staging", res.PositionalMap["env"])
	}
	if extra, _ := res.PositionalMap["extra"].([]any); len(extra) != 2 || extra[0] != "app1" || extra[1] != "app2" {
		t.Errorf("extra = %v, want [app1 app2]", extra)
	}
}

func TestParse_DefaultsAndShortBundling(t *testing.T) {
	spec := sampleSpec()
	res, err := spec.Parse("falcula run deploy", []string{"-vt/opt", "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Flags["verbose"] != true || res.Flags["tmpdir"] != "/opt" || res.Flags["retries"] != int64(3) || res.Flags["ratio"] != 0.5 {
		t.Errorf("unexpected flags: %#v", res.Flags)
	}
}

func TestParse_SubcommandsAndInheritedFlags(t *testing.T) {
	spec := sampleSpec()
	res, err := spec.Parse("falcula run deploy", []string{"db", "migrate", "-vn", "--tmpdir=/data"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Command, []string{"db", "migrate"}) {
		t.Errorf("command = %v, want [db migrate]", res.Command)
	}
	if res.Flags["verbose"] != true || res.Flags["dry-run"] != true || res.Flags["tmpdir"] != "/data" {
		t.Errorf("flags = %#v", res.Flags)
	}
	if res.PositionalMap["target"] != "all" {
		t.Errorf("target = %v, want default 'all'", res.PositionalMap["target"])
	}
}

func TestParse_DoubleDashEndsFlagParsing(t *testing.T) {
	spec := sampleSpec()
	res, err := spec.Parse("falcula run deploy", []string{"-v", "--", "prod", "--not-a-flag", "-h"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Flags["verbose"] != true || res.PositionalMap["env"] != "prod" {
		t.Fatalf("unexpected parse result: %#v", res)
	}
	extra := res.PositionalMap["extra"].([]any)
	if len(extra) != 2 || extra[0] != "--not-a-flag" || extra[1] != "-h" {
		t.Errorf("post-'--' extra = %v, want [--not-a-flag -h]", extra)
	}
}

func TestParse_HelpReturnsErrHelpRequested(t *testing.T) {
	spec := sampleSpec()
	res, err := spec.Parse("falcula run deploy", []string{"db", "migrate", "--help"})
	if !errors.Is(err, ErrHelpRequested) {
		t.Fatalf("err = %v, want ErrHelpRequested", err)
	}
	for _, want := range []string{"Run migrations", "falcula run deploy db migrate", "--dry-run", "--tmpdir", "-h, --help"} {
		if !strings.Contains(res.HelpText, want) {
			t.Errorf("help text missing %q:\n%s", want, res.HelpText)
		}
	}
}

func TestParse_ValidationErrors(t *testing.T) {
	spec := sampleSpec()
	badCases := [][]string{
		{},                            // missing required positional 'env'
		{"invalid-env"},               // choices violation
		{"--tmpdir=relative", "dev"},  // regex violation (^/)
		{"--retries=abc", "dev"},      // int parse error
		{"--unknown", "dev"},          // unknown flag
		{"--tmpdir"},                  // missing value
	}
	for _, args := range badCases {
		if _, err := spec.Parse("falcula run deploy", args); err == nil {
			t.Errorf("Parse(%q) expected an error", args)
		}
	}
}

func TestComplete_FlagsSubcommandsAndChoices(t *testing.T) {
	spec := sampleSpec()

	// Root completion: subcommands + positional choices
	cands, allowFile := spec.Complete(nil, "")
	if allowFile || !slices.Contains(cands, "db\tDatabase operations") || !slices.Contains(cands, "staging\tTarget environment") {
		t.Errorf("root completion = %q, allowFile=%v", cands, allowFile)
	}

	// Flag completion after subcommand (includes inherited + local flags)
	cands, allowFile = spec.Complete([]string{"db", "migrate"}, "--")
	if allowFile || !slices.Contains(cands, "--dry-run\tDry run mode") || !slices.Contains(cands, "--tmpdir\tTemporary directory") {
		t.Errorf("subcommand flag completion = %q, allowFile=%v", cands, allowFile)
	}

	// --tag= completion with choices
	cands, allowFile = spec.Complete(nil, "--tag=v")
	if allowFile || !slices.Equal(cands, []string{"--tag=v1", "--tag=v2"}) {
		t.Errorf("--tag=v completion = %q, allowFile=%v", cands, allowFile)
	}

	// After --, flags are not suggested
	cands, _ = spec.Complete([]string{"--"}, "--")
	if len(cands) != 0 {
		t.Errorf("post-'--' flag completion = %q, want empty", cands)
	}

	// MenuCommandPaths returns leaf subcommand paths
	paths := spec.MenuCommandPaths()
	if len(paths) != 1 || !slices.Equal(paths[0], []string{"db", "migrate"}) {
		t.Errorf("MenuCommandPaths = %v, want [[db migrate]]", paths)
	}
}

func TestValidate_RejectsInvalidSpecs(t *testing.T) {
	badSpecs := []*CommandSpec{
		{Flags: map[string]*FlagSpec{"help": {}}},
		{Flags: map[string]*FlagSpec{"bad": {Short: "h"}}},
		{Flags: map[string]*FlagSpec{"a": {Short: "x"}, "b": {Short: "x"}}},
		{Flags: map[string]*FlagSpec{"re": {Regex: "["}}},
		{Flags: map[string]*FlagSpec{"n": {Type: TypeInt, Default: "not-int"}}},
		{Positional: []*PositionalSpec{{Name: "a", Variadic: true}, {Name: "b"}}},
		{Positional: []*PositionalSpec{{Name: "a"}, {Name: "b", Required: true}}},
	}
	for i, s := range badSpecs {
		if err := s.Validate(); err == nil {
			t.Errorf("spec %d: expected Validate error", i)
		}
	}
}
