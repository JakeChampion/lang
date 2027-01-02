vim.filetype.add({
  extension = { fern = "fern" },
  pattern = { [".*%.fern%.md"] = { "markdown.fern", { priority = 10 } } },
})
