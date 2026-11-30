---@meta

---@class FalculaCmdParsedArgs Parsed command line arguments produced by a task's `cli` specification in `falcula.yaml`.
---@field command string[] Matched subcommand path (empty table if the root command was invoked).
---@field flags table<string, string|number|boolean|string[]> Resolved flag values (including defaults), keyed by long flag name.
---@field positional (string|number|boolean)[] Typed positional arguments in order.
---@field positional_map table<string, string|number|boolean|(string|number|boolean)[]> Typed positional arguments keyed by their configured `name`.
---@field raw string[] Original raw arguments passed to the task.

---@class FalculaCmd Module to access the command line arguments.
---@field args string[] The command line arguments provided by the user with `falcula run` or selected in the TUI.
local M = {}

---Get the available command line arguments: the `args` option of the task in the project configuration file (falcula.yaml).
---The TUI offers them to re-run the script with other arguments.
---@return string[][] The available command line arguments.
function M.get_available_args() end

---Get the parsed command line arguments according to the task's `cli` specification in `falcula.yaml`.
---Returns `nil` if the task does not define a `cli` block.
---@return FalculaCmdParsedArgs?
function M.get_parsed_args() end

return M
