;;; fern-ts-mode.el --- Major mode for Fern -*- lexical-binding: t; -*-

;; Author: The Fern project
;; URL: https://github.com/JakeChampion/lang
;; Version: 0.1.0
;; Package-Requires: ((emacs "29.1"))
;; Keywords: languages

;;; Commentary:

;; A major mode for Fern that uses tree-sitter for the colours, the
;; indentation and the list of declarations.  `eglot' starts `fern -lsp'.
;; editors/README.md of the repository tells how to build the parser.

;;; Code:

(require 'treesit)
(eval-when-compile (require 'rx))
(defvar eglot-server-programs)

(defgroup fern nil
  "Support for the Fern language."
  :group 'languages)

(defcustom fern-ts-mode-indent-offset 2
  "The number of spaces of one level of indentation."
  :type 'integer
  :safe 'integerp)

(defvar fern-ts-mode--syntax-table
  (let ((table (make-syntax-table)))
    (modify-syntax-entry ?/ ". 12" table)
    (modify-syntax-entry ?\n ">" table)
    (modify-syntax-entry ?_ "_" table)
    (modify-syntax-entry ?' "\"" table)
    (dolist (operator '(?+ ?- ?* ?% ?& ?| ?^ ?! ?~ ?< ?> ?= ??))
      (modify-syntax-entry operator "." table))
    table)
  "The syntax table of `fern-ts-mode'.")

(defconst fern-ts-mode--keywords
  '("as" "borrow" "break" "const" "continue" "defer" "dyn" "else" "ensures"
    "enum" "errdefer" "for" "function" "if" "impl" "import" "in" "let" "loop"
    "match" "once" "opaque" "own" "pub" "requires" "resource" "return" "send"
    "struct" "trait" "type" "unsafe" "use" "when" "while"))

(defconst fern-ts-mode--operators
  '("!" "!=" "%" "%=" "%?" "&" "&&" "&=" "*" "*=" "*?" "*|" "+" "+=" "+?" "+|"
    "-" "-=" "-?" "-|" ".." "..=" "/" "/=" "/?" "<" "<<" "<<=" "<<?" "<<|" "<="
    "=" "==" "=>" ">" ">=" ">>" ">>=" ">>?" "?" "^" "^=" "|" "|=" "|>" "||" "~"))

(defun fern-ts-mode--font-lock ()
  "The rules for the colours."
  (treesit-font-lock-rules
   :language 'fern
   :feature 'comment
   '((comment) @font-lock-comment-face)

   :language 'fern
   :feature 'definition
   '((function_declaration name: (identifier) @font-lock-function-name-face)
     (struct_declaration name: (identifier) @font-lock-type-face)
     (enum_declaration name: (identifier) @font-lock-type-face)
     (trait_declaration name: (identifier) @font-lock-type-face)
     (const_declaration name: (identifier) @font-lock-constant-face)
     (let_statement pattern: (identifier) @font-lock-variable-name-face)
     (parameter name: (identifier) @font-lock-variable-name-face)
     (receiver name: (identifier) @font-lock-variable-name-face))

   :language 'fern
   :feature 'keyword
   `([,@fern-ts-mode--keywords] @font-lock-keyword-face
     (function_modifier) @font-lock-keyword-face)

   :language 'fern
   :feature 'string
   '((string "\"" @font-lock-string-face)
     (string_content) @font-lock-string-face
     (format_string ["f\"" "\""] @font-lock-string-face)
     (character) @font-lock-string-face
     (byte) @font-lock-string-face)

   :language 'fern
   :feature 'escape-sequence
   '([(escape_sequence) (brace_escape)] @font-lock-escape-face)

   :language 'fern
   :feature 'type
   '((primitive_type) @font-lock-type-face
     (named_type name: (identifier) @font-lock-type-face)
     (type_parameter name: (identifier) @font-lock-type-face))

   :language 'fern
   :feature 'attribute
   '((attribute "@" @font-lock-preprocessor-face
                name: _ @font-lock-preprocessor-face))

   :language 'fern
   :feature 'constant
   '((boolean) @font-lock-constant-face
     (variant name: (identifier) @font-lock-constant-face)
     ((identifier) @font-lock-constant-face
      (:match "\\`[A-Z][A-Z0-9_]+\\'" @font-lock-constant-face)))

   :language 'fern
   :feature 'number
   '([(number) (float)] @font-lock-number-face)

   :language 'fern
   :feature 'call
   '((call_expression function: (identifier) @font-lock-function-call-face)
     (call_expression
      function: (field_expression
                 name: (identifier) @font-lock-function-call-face)))

   :language 'fern
   :feature 'property
   '((field_declaration name: (identifier) @font-lock-property-name-face)
     (field_value name: (identifier) @font-lock-property-name-face)
     (field_expression name: (identifier) @font-lock-property-use-face))

   :language 'fern
   :feature 'operator
   `([,@fern-ts-mode--operators] @font-lock-operator-face)

   :language 'fern
   :feature 'bracket
   '((["(" ")" "[" "]" "{" "}"]) @font-lock-bracket-face)

   :language 'fern
   :feature 'delimiter
   '((["," "." ":" "::" ";"]) @font-lock-delimiter-face)))

(defvar fern-ts-mode--indent-rules
  `((fern
     ((parent-is "source_file") column-0 0)
     ((node-is ,(rx (any "]})"))) parent-bol 0)
     ((parent-is ,(rx bos
                      (or "block" "match_arms" "parameters" "arguments"
                          "field_declarations" "variants" "trait_body"
                          "impl_body" "struct_expression" "map_expression"
                          "array_expression" "tuple_expression"
                          "binary_expression" "field_expression"
                          "let_statement")
                      eos))
      parent-bol fern-ts-mode-indent-offset)
     (no-node parent-bol 0)
     (catch-all parent-bol 0)))
  "The rules for the indentation.")

(defun fern-ts-mode--name (node)
  "The name of the declaration NODE."
  (treesit-node-text (treesit-node-child-by-field-name node "name") t))

;;;###autoload
(define-derived-mode fern-ts-mode prog-mode "Fern"
  "Major mode for Fern, with tree-sitter."
  :syntax-table fern-ts-mode--syntax-table
  (setq-local comment-start "// ")
  (setq-local comment-end "")
  (setq-local comment-start-skip (rx "//" (* "/") (* (syntax whitespace))))
  (setq-local indent-tabs-mode nil)
  (setq-local electric-indent-chars (append "{}()[]" electric-indent-chars))
  (when (treesit-ready-p 'fern)
    (treesit-parser-create 'fern)
    (setq-local treesit-font-lock-settings (fern-ts-mode--font-lock))
    (setq-local treesit-font-lock-feature-list
                '((comment definition)
                  (keyword string)
                  (attribute constant escape-sequence number type)
                  (bracket call delimiter operator property)))
    (setq-local treesit-simple-indent-rules fern-ts-mode--indent-rules)
    (setq-local treesit-defun-type-regexp
                (rx bos (or "function" "struct" "enum" "trait" "impl")
                    "_declaration" eos))
    (setq-local treesit-defun-name-function #'fern-ts-mode--name)
    (setq-local treesit-simple-imenu-settings
                '(("Function" "\\`function_declaration\\'" nil nil)
                  ("Struct" "\\`struct_declaration\\'" nil nil)
                  ("Enum" "\\`enum_declaration\\'" nil nil)
                  ("Trait" "\\`trait_declaration\\'" nil nil)
                  ("Constant" "\\`const_declaration\\'" nil nil)))
    (treesit-major-mode-setup)))

;;;###autoload
(add-to-list 'auto-mode-alist '("\\.fern\\'" . fern-ts-mode))

(with-eval-after-load 'eglot
  (add-to-list 'eglot-server-programs
               '((fern-ts-mode :language-id "fern") . ("fern" "-lsp"))))

(provide 'fern-ts-mode)
;;; fern-ts-mode.el ends here
