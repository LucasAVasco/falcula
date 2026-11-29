---@meta

---@class FalculaProcess Operational system processes module.
local M = {}

---@class (exact) FalculaProcessProviderOpts: FalculaServiceProviderOpts Options for a process provider.
---@field cwd? string Working directory for the commands (relative to the current Lua file, or absolute). Overridden by service `cwd` or command `dir` if set.

---@class (exact) FalculaProcessServiceOpts: FalculaServiceServiceOpts Options for a process service.
---@field cwd? string Working directory for the commands (relative to the current Lua file, or absolute). Overrides the provider `cwd`; overridden by command `dir` if set.

---@class FalculaProcessProvider Service provider for operational system processes.
M.Provider = {}

---Create a new process service provider.
---@param name string Name of the service.
---@param prepare_cmd? string|string[] Command to run before the main command. Ignored if `nil`.
---@param main_cmd? string|string[] Command to run. Ignored if `nil`.
---@param opts? FalculaProcessProviderOpts Options for the provider.
---@return FalculaProcessProvider
function M.Provider:new(name, prepare_cmd, main_cmd, opts) end

---Create a new list of process service providers.
---@param arg_list table[] List of arguments for each provider.
---@return FalculaProcessProvider[]
function M.Provider:new_list(arg_list) end

---Get the name of the service provider.
---@return string
function M.Provider:get_name() end

---Create a new service.
---@param opts? FalculaProcessServiceOpts Options for the service.
---@return FalculaServiceService
function M.Provider:new_service(opts) end

---Create a new process service directly without creating a provider.
---@param name string Name of the service.
---@param prepare_cmd? string|string[] Command to run before the main command. Ignored if `nil`.
---@param main_cmd? string|string[] Command to run. Ignored if `nil`.
---@param opts? FalculaProcessServiceOpts Options for the service.
---@return FalculaServiceService
function M.new_service(name, prepare_cmd, main_cmd, opts) end

---Create a list of process services directly without creating providers.
---@param arg_list table[] List of argument tables (`{ name, prepare_cmd, main_cmd, opts }`) for each service.
---@return FalculaServiceService[]
function M.new_service_list(arg_list) end

return M
