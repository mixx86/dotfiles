-- reviewed.lua: marca líneas de código como "entendidas", con persistencia
-- entre sesiones.
--
--   <leader>r      normal: marca/desmarca la línea actual
--                  visual: marca/desmarca las líneas seleccionadas
--   ]r  /  [r      salta a la siguiente / anterior línea NO entendida
--   :Reviewed      progreso del fichero actual (líneas no vacías)
--
-- Las marcas se guardan en stdpath("data")/reviewed.json, por ruta absoluta
-- de fichero, con el número de línea y su texto. Si el fichero cambia (rebase,
-- edición), al abrirlo cada marca se recoloca en la línea idéntica más cercana.

local M = {}

local ns = vim.api.nvim_create_namespace("reviewed")
local db_path = vim.fn.stdpath("data") .. "/reviewed.json"
local db = nil

local function load_db()
    if db then
        return db
    end
    local f = io.open(db_path, "r")
    if f then
        local ok, data = pcall(vim.json.decode, f:read("*a"))
        f:close()
        db = (ok and type(data) == "table") and data or {}
    else
        db = {}
    end
    return db
end

local function save_db()
    vim.fn.mkdir(vim.fn.fnamemodify(db_path, ":h"), "p")
    local f = io.open(db_path, "w")
    if not f then
        vim.notify("reviewed: no puedo escribir " .. db_path, vim.log.levels.ERROR)
        return
    end
    f:write(vim.json.encode(db))
    f:close()
end

local function buf_key(buf)
    local name = vim.api.nvim_buf_get_name(buf)
    if name == "" then
        return nil
    end
    return vim.fn.fnamemodify(name, ":p")
end

local function is_marked(buf, row)
    return #vim.api.nvim_buf_get_extmarks(buf, ns, { row, 0 }, { row, 0 }, {}) > 0
end

local function mark(buf, row)
    if is_marked(buf, row) then
        return
    end
    vim.api.nvim_buf_set_extmark(buf, ns, row, 0, {
        sign_text = "✓",
        sign_hl_group = "ReviewedSign",
        number_hl_group = "ReviewedNr",
        line_hl_group = "ReviewedLine",
        priority = 5,
    })
end

local function unmark(buf, row)
    for _, m in ipairs(vim.api.nvim_buf_get_extmarks(buf, ns, { row, 0 }, { row, 0 }, {})) do
        vim.api.nvim_buf_del_extmark(buf, ns, m[1])
    end
end

-- Guarda las marcas del buffer en su posición actual (las extmarks se mueven
-- solas si editas el fichero).
local function persist(buf)
    local key = buf_key(buf)
    if not key then
        return
    end
    local entries = {}
    for _, m in ipairs(vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, {})) do
        local row = m[2]
        local text = vim.api.nvim_buf_get_lines(buf, row, row + 1, false)[1] or ""
        table.insert(entries, { l = row + 1, t = text })
    end
    load_db()[key] = (#entries > 0) and entries or nil
    save_db()
end

local function restore(buf)
    local key = buf_key(buf)
    if not key then
        return
    end
    local entries = load_db()[key]
    if not entries then
        return
    end
    vim.api.nvim_buf_clear_namespace(buf, ns, 0, -1)
    local lines = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
    local lost = 0
    for _, e in ipairs(entries) do
        local row = nil
        if lines[e.l] == e.t then
            row = e.l - 1
        else
            -- El fichero ha cambiado: busca la línea idéntica más cercana.
            for delta = 1, 300 do
                if lines[e.l - delta] == e.t then
                    row = e.l - delta - 1
                    break
                end
                if lines[e.l + delta] == e.t then
                    row = e.l + delta - 1
                    break
                end
            end
        end
        if row then
            mark(buf, row)
        else
            lost = lost + 1
        end
    end
    if lost > 0 then
        vim.notify(("reviewed: %d líneas marcadas ya no se encuentran (el fichero cambió)"):format(lost),
            vim.log.levels.WARN)
    end
end

-- Si todas las líneas del rango están marcadas, las desmarca; si no, las marca.
local function toggle(first, last)
    local buf = vim.api.nvim_get_current_buf()
    local all = true
    for row = first, last do
        if not is_marked(buf, row) then
            all = false
            break
        end
    end
    for row = first, last do
        if all then
            unmark(buf, row)
        else
            mark(buf, row)
        end
    end
    persist(buf)
end

local function jump(dir)
    local buf = vim.api.nvim_get_current_buf()
    local n = vim.api.nvim_buf_line_count(buf)
    local row = vim.fn.line(".") - 1 + dir
    while row >= 0 and row < n do
        local text = vim.api.nvim_buf_get_lines(buf, row, row + 1, false)[1]
        if text:match("%S") and not is_marked(buf, row) then
            vim.api.nvim_win_set_cursor(0, { row + 1, 0 })
            return
        end
        row = row + dir
    end
    vim.notify("reviewed: no quedan líneas sin marcar en esa dirección")
end

local function set_hl()
    vim.api.nvim_set_hl(0, "ReviewedSign", { fg = "#a8c080" })
    vim.api.nvim_set_hl(0, "ReviewedNr", { fg = "#a8c080" })
    vim.api.nvim_set_hl(0, "ReviewedLine", { bg = "#101a10" })
end

function M.setup()
    set_hl()

    local group = vim.api.nvim_create_augroup("reviewed", { clear = true })
    vim.api.nvim_create_autocmd("ColorScheme", { group = group, callback = set_hl })
    vim.api.nvim_create_autocmd("BufReadPost", {
        group = group,
        callback = function(args)
            restore(args.buf)
        end,
    })
    vim.api.nvim_create_autocmd("BufWritePost", {
        group = group,
        callback = function(args)
            if #vim.api.nvim_buf_get_extmarks(args.buf, ns, 0, -1, { limit = 1 }) > 0 then
                persist(args.buf)
            end
        end,
    })

    vim.keymap.set("n", "<leader>r", function()
        local row = vim.fn.line(".") - 1
        toggle(row, row)
    end, { desc = "reviewed: marcar/desmarcar línea" })

    vim.keymap.set("x", "<leader>r", function()
        local a, b = vim.fn.line("v"), vim.fn.line(".")
        if a > b then
            a, b = b, a
        end
        vim.api.nvim_feedkeys(vim.keycode("<Esc>"), "nx", false)
        toggle(a - 1, b - 1)
    end, { desc = "reviewed: marcar/desmarcar selección" })

    vim.keymap.set("n", "]r", function()
        jump(1)
    end, { desc = "reviewed: siguiente línea sin entender" })
    vim.keymap.set("n", "[r", function()
        jump(-1)
    end, { desc = "reviewed: anterior línea sin entender" })

    vim.api.nvim_create_user_command("Reviewed", function()
        local buf = vim.api.nvim_get_current_buf()
        local total, done = 0, 0
        for i, text in ipairs(vim.api.nvim_buf_get_lines(buf, 0, -1, false)) do
            if text:match("%S") then
                total = total + 1
                if is_marked(buf, i - 1) then
                    done = done + 1
                end
            end
        end
        vim.notify(("entendidas: %d / %d líneas (%.0f%%)"):format(
            done, total, total > 0 and 100 * done / total or 0))
    end, {})
end

return M
