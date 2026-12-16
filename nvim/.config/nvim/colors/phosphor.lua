-- ~/.config/nvim/lua/theme.lua

vim.cmd("highlight clear")
vim.g.colors_name = "phosphor"

local set = vim.api.nvim_set_hl

-- UI
set(0, "Normal",       { fg = "#d0d0d0", bg = "#0a0a0a" })
set(0, "NormalFloat",  { fg = "#d0d0d0", bg = "#0a0a0a" })
set(0, "FloatBorder",  { fg = "#555555", bg = "#0a0a0a" })
set(0, "CursorLine",   { bg = "#121212" })
set(0, "CursorLineNr", { fg = "#d0d0d0" })
set(0, "LineNr",       { fg = "#505050" })
set(0, "Visual",       { bg = "#303030" })
set(0, "Search",       { fg = "#0a0a0a", bg = "#c8c8c8" })
set(0, "IncSearch",    { fg = "#0a0a0a", bg = "#d8d8d8" })
set(0, "StatusLine",   { fg = "#c8c8c8", bg = "#121212" })
set(0, "StatusLineNC", { fg = "#707070", bg = "#0a0a0a" })
set(0, "VertSplit",    { fg = "#303030" })

-- Sintaxis
set(0, "Comment",   { fg = "#707070", bold = true })

set(0, "String",    { fg = "#a8c080" })
set(0, "Character", { fg = "#a8c080" })

set(0, "Number",    { fg = "#d0a070" })
set(0, "Float",     { fg = "#d0a070" })

set(0, "Function",  { fg = "#d8d8d8" })
set(0, "Identifier", { fg = "#d0d0d0" })

set(0, "Type",      { fg = "#b8b8b8" })
set(0, "Structure", { fg = "#b8b8b8" })

set(0, "Keyword",   { fg = "#c0c0c0" })
set(0, "Statement", { fg = "#c0c0c0" })
set(0, "Operator",  { fg = "#a8a8a8" })

set(0, "PreProc",   { fg = "#b0b0b0" })
set(0, "Constant",  { fg = "#c0c0c0" })
set(0, "Special",   { fg = "#b0b0b0" })

-- Diagnósticos
set(0, "DiagnosticError", { fg = "#d07070" })
set(0, "DiagnosticWarn",  { fg = "#d0a070" })
set(0, "DiagnosticInfo",  { fg = "#80a0b0" })
set(0, "DiagnosticHint",  { fg = "#808080" })
