if vim.g.loaded_strand then
  return
end
vim.g.loaded_strand = true

local function complete()
  return require("strand").complete()
end

vim.api.nvim_create_user_command("StrandReview", function(o)
  require("strand").review(o.args)
end, { nargs = "?", complete = complete, desc = "Review a strand: one diffview tab per repo" })

vim.api.nvim_create_user_command("StrandStatus", function(o)
  require("strand").show_status(o.args)
end, { nargs = "?", complete = complete, desc = "Show strand status" })
