-- A literate document has the filetype `markdown.fern` and its own settings.
if vim.bo.filetype == "fern" then
  vim.bo.commentstring = "// %s"
  vim.bo.comments = "://"
  vim.bo.expandtab = true
  vim.bo.shiftwidth = 2
  vim.bo.tabstop = 2
  vim.bo.smartindent = true
end

-- The parser is a file that you build: see editors/README.md.
if pcall(vim.treesitter.start) then
  vim.wo[0][0].foldmethod = "expr"
  vim.wo[0][0].foldexpr = "v:lua.vim.treesitter.foldexpr()"
  vim.wo[0][0].foldlevel = 99
end
