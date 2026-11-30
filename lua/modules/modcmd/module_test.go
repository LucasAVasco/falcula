package modcmd

import (
	"testing"

	"github.com/LucasAVasco/falcula/cliparser"
	"github.com/LucasAVasco/falcula/internal/testutil"
	"github.com/LucasAVasco/falcula/internal/testutil/testruntime"
)

func TestArgs_FollowTheCurrentScriptArguments(t *testing.T) {
	r := testruntime.New(t, nil, nil)
	m := testruntime.Configure(r, New())
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"cmd": m})

	m.SetCurrentScriptArgs([]string{"a", "b", "c"})
	if err := L.DoString(`args = require("cmd").args; assert(#args == 3 and args[3] == "c")`); err != nil {
		t.Fatal(err)
	}

	// The same table is updated in place (the old arguments are removed)
	m.SetCurrentScriptArgs([]string{"x"})
	if err := L.DoString(`assert(#args == 1 and args[1] == "x" and args[2] == nil)`); err != nil {
		t.Fatal(err)
	}
}

func TestGetAvailableArgs_ReturnsTheTaskArgs(t *testing.T) {
	r := testruntime.New(t, nil, nil)
	r.SetScriptAvailableArgs([][]string{{"dev"}, {"prod", "--verbose"}}) // The `args` option of the task

	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"cmd": testruntime.Configure(r, New())})
	err := L.DoString(`
		local cmd = require("cmd")
		local args = cmd.get_available_args()
		assert(#args == 2 and args[1][1] == "dev" and args[2][1] == "prod" and args[2][2] == "--verbose")
		assert(cmd.set_available_args == nil, "set_available_args was replaced by the 'args' option of the task")
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetParsedArgs_ReturnsTypedTableOrNil(t *testing.T) {
	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"cmd": testruntime.Configure(r, New())})

	// Nil when no CLI spec parsed
	if err := L.DoString(`assert(require("cmd").get_parsed_args() == nil)`); err != nil {
		t.Fatal(err)
	}

	r.SetParsedArgs(&cliparser.Result{
		Command:       []string{"db", "migrate"},
		Flags:         map[string]any{"tmpdir": "/tmp", "verbose": true, "retries": int64(3), "tags": []string{"a", "b"}},
		Positional:    []any{"prod"},
		PositionalMap: map[string]any{"env": "prod"},
		Raw:           []string{"db", "migrate", "-v", "prod"},
	})

	err := L.DoString(`
		local p = require("cmd").get_parsed_args()
		assert(p ~= nil)
		assert(#p.command == 2 and p.command[1] == "db" and p.command[2] == "migrate")
		assert(p.flags.tmpdir == "/tmp" and p.flags.verbose == true and p.flags.retries == 3)
		assert(#p.flags.tags == 2 and p.flags.tags[2] == "b")
		assert(#p.positional == 1 and p.positional[1] == "prod")
		assert(p.positional_map.env == "prod")
		assert(#p.raw == 4 and p.raw[4] == "prod")
	`)
	if err != nil {
		t.Fatal(err)
	}
}
