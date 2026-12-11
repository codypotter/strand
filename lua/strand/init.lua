-- strand.nvim: review a strand (one feature across several repos) in Neovim.
-- Each repo opens in its own diffview tab, diffed from where its branch left
-- the base to the current worktree: commits, uncommitted edits, new files.
local M = {}

M.config = {
  cmd = "strand", -- path to the strand CLI
  -- diffview can't show untracked files when diffing against a commit.
  -- "intent-to-add": mark them with `git add -N` so they appear as added files
  --   (contents aren't staged; `git rm --cached <file>` undoes it).
  -- "warn": leave the index alone and list them in a notification instead.
  untracked = "intent-to-add",
}

function M.setup(opts)
  M.config = vim.tbl_extend("force", M.config, opts or {})
end

local function notify(msg, level)
  vim.notify("strand: " .. msg, level or vim.log.levels.INFO)
end

-- Runs the CLI synchronously; returns stdout or nil, err.
local function strand(args)
  local cmd = { M.config.cmd }
  vim.list_extend(cmd, args)
  local ok, res = pcall(function()
    return vim.system(cmd, { text = true }):wait()
  end)
  if not ok then
    return nil, ("can't run %q: %s"):format(M.config.cmd, res)
  end
  if res.code ~= 0 then
    return nil, vim.trim(res.stderr ~= "" and res.stderr or res.stdout)
  end
  return res.stdout
end

local function status(target)
  local args = { "status", "--json" }
  if target and target ~= "" then
    table.insert(args, target)
  end
  local out, err = strand(args)
  if not out then
    return nil, err
  end
  return vim.json.decode(out)
end

--- Open one diffview tab per changed repo in the strand.
--- @param target string|nil strand name or path; nil = strand containing cwd
function M.review(target)
  if vim.fn.exists(":DiffviewOpen") ~= 2 then
    notify("review needs sindrets/diffview.nvim", vim.log.levels.ERROR)
    return
  end
  local st, err = status(target)
  if not st then
    notify(err, vim.log.levels.ERROR)
    return
  end
  local first, skipped, unshown = nil, {}, {}
  for _, r in ipairs(st.repos) do
    if r.missing or (r.error and r.error ~= "") then
      table.insert(skipped, r.name .. " (" .. (r.missing and "missing" or r.error) .. ")")
    elseif #r.changed > 0 then
      local untracked = {}
      for _, f in ipairs(r.changed) do
        if f.status == "?" then
          table.insert(untracked, f.path)
        end
      end
      if #untracked > 0 then
        if M.config.untracked == "intent-to-add" then
          local cmd = { "git", "-C", r.path, "add", "--intent-to-add", "--" }
          vim.list_extend(cmd, untracked)
          local res = vim.system(cmd, { text = true }):wait()
          if res.code ~= 0 then
            notify(r.name .. ": git add -N failed: " .. vim.trim(res.stderr), vim.log.levels.WARN)
          end
        else
          for _, p in ipairs(untracked) do
            table.insert(unshown, r.name .. "/" .. p)
          end
        end
      end
      vim.cmd(("DiffviewOpen %s -C%s"):format(r.merge_base, vim.fn.fnameescape(r.path)))
      vim.t.strand_repo = r.name
      first = first or vim.api.nvim_get_current_tabpage()
    end
  end
  if not first then
    notify(("%s: no changes yet"):format(st.name))
    return
  end
  vim.api.nvim_set_current_tabpage(first)
  if #skipped > 0 then
    notify("skipped " .. table.concat(skipped, ", "), vim.log.levels.WARN)
  end
  if #unshown > 0 then
    notify("new files not shown (untracked): " .. table.concat(unshown, ", "), vim.log.levels.WARN)
  end
end

--- Show `strand status` in a scratch split.
function M.show_status(target)
  local args = { "status" }
  if target and target ~= "" then
    table.insert(args, target)
  end
  local out, err = strand(args)
  if not out then
    notify(err, vim.log.levels.ERROR)
    return
  end
  vim.cmd("botright new")
  local buf = vim.api.nvim_get_current_buf()
  vim.bo[buf].buftype = "nofile"
  vim.bo[buf].bufhidden = "wipe"
  vim.api.nvim_buf_set_lines(buf, 0, -1, false, vim.split(out, "\n", { trimempty = true }))
  vim.bo[buf].modifiable = false
  vim.keymap.set("n", "q", "<cmd>close<cr>", { buffer = buf, nowait = true })
end

function M.complete()
  local out = strand({ "ls", "-q" })
  return out and vim.split(out, "\n", { trimempty = true }) or {}
end

--- Tabline label helper: returns the strand repo shown in a tab, or nil.
function M.tab_repo(tabpage)
  local ok, name = pcall(vim.api.nvim_tabpage_get_var, tabpage or 0, "strand_repo")
  return ok and name or nil
end

return M
