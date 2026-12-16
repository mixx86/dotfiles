vim.g.mapleader = " "

vim.opt.number = true
vim.opt.relativenumber = true
vim.opt.expandtab = true
vim.opt.shiftwidth = 4
vim.opt.tabstop = 4
vim.opt.smartindent = true
vim.opt.ignorecase = true
vim.opt.smartcase = true
vim.opt.hlsearch = false
vim.opt.incsearch = true
vim.opt.termguicolors = true
vim.opt.mouse = "a"

vim.keymap.set("n", "<C-d>", "<C-d>zz")
vim.keymap.set("n", "<C-u>", "<C-u>zz")

vim.keymap.set("n", "<Esc>", "<cmd>nohlsearch<CR>")

vim.keymap.set("n", "<leader>f", function()
    vim.cmd("%!clang-format -style='{BasedOnStyle: LLVM, ColumnLimit: 80}'")
end)

local lazypath = vim.fn.stdpath("data") .. "/lazy/lazy.nvim"

local xen_format = function()
    local view = vim.fn.winsaveview()

    vim.cmd([[%!clang-format -style='{BasedOnStyle: LLVM, ColumnLimit: 80, IndentWidth: 4, TabWidth: 4, UseTab: Never, BreakBeforeBraces: Linux, AllowShortFunctionsOnASingleLine: Empty, AllowShortIfStatementsOnASingleLine: Never, AllowShortLoopsOnASingleLine: Never, BinPackArguments: true, BinPackParameters: true, PenaltyBreakBeforeFirstCallParameter: 1000}']])

    vim.fn.winrestview(view)
end

vim.keymap.set("n", "<leader>f", function()
    vim.cmd("%!xen-clang-format")
end)

if not vim.loop.fs_stat(lazypath) then
    vim.fn.system({
        "git",
        "clone",
        "--filter=blob:none",
        "https://github.com/folke/lazy.nvim.git",
        "--branch=stable",
        lazypath,
    })
end

vim.opt.rtp:prepend(lazypath)

require("lazy").setup({
    {
        "nvim-telescope/telescope.nvim",
        dependencies = {
            "nvim-lua/plenary.nvim",
        },
    },
{
    "lewis6991/gitsigns.nvim",
    opts = {
        preview_config = {
            border = "rounded",
            style = "minimal",
            relative = "cursor",
            row = 0,
            col = 1,
        },

        on_attach = function(bufnr)
            vim.keymap.set("n", "<Esc>", function()
                for _, win in ipairs(vim.api.nvim_list_wins()) do
                    local config = vim.api.nvim_win_get_config(win)

                    if config.relative ~= "" then
                        vim.api.nvim_win_close(win, true)
                    end
                end

                vim.cmd("nohlsearch")
            end, {
                buffer = bufnr,
                silent = true,
            })
        end,
    },
},
{
    "hrsh7th/nvim-cmp",
    dependencies = {
        "hrsh7th/cmp-nvim-lsp",
        "hrsh7th/cmp-buffer",
        "hrsh7th/cmp-path",
        "L3MON4D3/LuaSnip",
        "saadparwaiz1/cmp_luasnip",
    },
    config = function()
        local cmp = require("cmp")

        cmp.setup({
            snippet = {
                expand = function(args)
                    require("luasnip").lsp_expand(args.body)
                end,
            },

            mapping = cmp.mapping.preset.insert({
                ["<C-Space>"] = cmp.mapping.complete(),
                ["<CR>"] = cmp.mapping.confirm({ select = true }),
                ["<Tab>"] = cmp.mapping.select_next_item(),
                ["<S-Tab>"] = cmp.mapping.select_prev_item(),
                ["<C-e>"] = cmp.mapping.abort(),
            }),

            sources = {
                { name = "nvim_lsp" },
                { name = "buffer" },
                { name = "path" },
                { name = "luasnip" },
            },
        })
    end,
},
{
    "stevearc/oil.nvim",
    dependencies = {
        "nvim-tree/nvim-web-devicons",
    },
    config = function()
        require("oil").setup({
            default_file_explorer = false,

            view_options = {
                show_hidden = true,
            },

            float = {
                padding = 2,
                max_width = 80,
                max_height = 30,
                border = "rounded",
                win_options = {
                    winblend = 0,
                },
            },

            keymaps = {
                ["q"] = "actions.close",
                ["<Esc>"] = "actions.close",
            },
        })

        vim.keymap.set("n", "<leader>e", function()
            require("oil").toggle_float()
        end)
    end,
},
{
    "neovim/nvim-lspconfig",
    config = function()
        vim.lsp.enable("rust_analyzer")
        vim.lsp.enable("gopls")
        vim.lsp.enable("clangd")
    end,
},
})

vim.cmd("colorscheme phosphor")

vim.api.nvim_set_hl(0, "NormalFloat", {
    link = "Normal",
})

vim.api.nvim_set_hl(0, "FloatBorder", {
    fg = vim.api.nvim_get_hl(0, { name = "Normal", link = false }).fg,
    bg = vim.api.nvim_get_hl(0, { name = "Normal", link = false }).bg,
})

local builtin = require("telescope.builtin")

vim.keymap.set("n", "<leader>ff", builtin.find_files)
vim.keymap.set("n", "<leader>fg", builtin.live_grep)
vim.keymap.set("n", "<leader>fb", builtin.buffers)

-- Space solo es leader: nunca mueve el cursor (si no, Space + d = mover + borrar)
vim.keymap.set({ "n", "x" }, "<Space>", "<Nop>")

vim.keymap.set({ "n", "x" }, "<leader>d", function()
    if vim.fn.mode():match("[vV\22]") then
        vim.api.nvim_feedkeys(vim.keycode("<Esc>"), "nx", false)
    end
    local win = vim.diagnostic.open_float(nil, {
        border = "rounded",
        focus = false,
    })
    if not win then
        vim.notify("sin diagnosticos en esta linea")
    end
end)
vim.keymap.set("n", "<leader>D", vim.diagnostic.setloclist)

vim.keymap.set("n", "<leader>bn", "<cmd>bnext<CR>")
vim.keymap.set("n", "<leader>bp", "<cmd>bprevious<CR>")
vim.keymap.set("n", "<leader>bd", "<cmd>bdelete<CR>")

vim.keymap.set("n", "<leader>gd", require("gitsigns").preview_hunk)
vim.keymap.set("n", "<leader>gb", "<cmd>Gitsigns blame_line<CR>")

vim.keymap.set("v", "<Tab>", ">gv")
vim.keymap.set("v", "<S-Tab>", "<gv")

vim.opt.clipboard = "unnamedplus"

-- Marcar código entendido: <leader>r, ]r / [r, :Reviewed (ver lua/reviewed.lua)
require("reviewed").setup()
