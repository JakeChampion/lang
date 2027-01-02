; A later pattern is stronger than an earlier one.

(identifier) @variable

(comment) @comment

; Literals
(string) @string
(format_string) @string
(escape_sequence) @string.escape
(brace_escape) @string.escape
(character) @string.special
(byte) @string.special
(number) @number
(float) @number.float
(boolean) @boolean
(interpolation "{" @punctuation.special "}" @punctuation.special)

; Names that start with a capital letter are types, variants or constants.
((identifier) @type
  (#match? @type "^[A-Z]"))
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z0-9_]+$"))
((identifier) @constant.builtin
  (#match? @constant.builtin "^(None|Some|Ok|Err)$"))

; Types
(primitive_type) @type.builtin
(named_type name: (identifier) @type)
((named_type name: (identifier) @type.builtin)
  (#match? @type.builtin "^(bool|str|char|Self|Option|Result|Map|Cell)$"))
(named_type module: (identifier) @module)
(associated_type_path name: (identifier) @type)
(type_parameter name: (identifier) @type)
(struct_declaration name: (identifier) @type)
(enum_declaration name: (identifier) @type)
(trait_declaration name: (identifier) @type)
(resource_declaration name: (identifier) @type)
(associated_type name: (identifier) @type)
(variant name: (identifier) @constructor)

; Declarations and bindings
(const_declaration name: (identifier) @constant)
(associated_const name: (identifier) @constant)
(field_declaration name: (identifier) @property)
(parameter name: (identifier) @variable.parameter)
(receiver name: (identifier) @variable.parameter)
((identifier) @variable.builtin
  (#eq? @variable.builtin "self"))
(import alias: (identifier) @module)
(labeled_statement label: (identifier) @label)
(break_statement label: (identifier) @label)
(continue_statement label: (identifier) @label)

; Members, calls and functions
(field_expression name: (identifier) @property)
(field_value name: (identifier) @property)
(field_pattern name: (identifier) @property)
(named_argument name: (identifier) @variable.parameter)
(call_expression function: (identifier) @function.call)
(call_expression function: (index_expression value: (identifier) @function.call))
(call_expression function: (type_application function: (identifier) @function.call))
(call_expression function: (field_expression name: (identifier) @function.method.call))
((call_expression function: (identifier) @constructor)
  (#match? @constructor "^[A-Z]"))
((call_expression function: (field_expression name: (identifier) @constructor))
  (#match? @constructor "^[A-Z]"))
(variant_pattern name: (identifier) @constructor)
(variant_pattern name: (qualified_name (identifier) @module (identifier) @constructor .))
(function_declaration name: (identifier) @function)
(function_declaration receiver: (receiver) name: (identifier) @function.method)

(attribute "@" @attribute name: _ @attribute)

; Words
[
  "as"
  "const"
  "dyn"
  "enum"
  "for"
  "impl"
  "in"
  "let"
  "match"
  "resource"
  "struct"
  "trait"
  "type"
  "when"
] @keyword

[
  "borrow"
  "ensures"
  "once"
  "opaque"
  "own"
  "pub"
  "requires"
  "send"
  "unsafe"
] @keyword.modifier

(function_modifier) @keyword.modifier

"function" @keyword.function

[
  "import"
  "use"
] @keyword.import

[
  "if"
  "else"
] @keyword.conditional

[
  "while"
  "loop"
  "break"
  "continue"
] @keyword.repeat

(for_statement ["for" "in"] @keyword.repeat)

[
  "return"
  "defer"
  "errdefer"
] @keyword.return

[
  "-"
  "-="
  "-?"
  "-|"
  "!"
  "!="
  ".."
  "..="
  "*"
  "*="
  "*?"
  "*|"
  "/"
  "/="
  "/?"
  "&"
  "&&"
  "&="
  "%"
  "%="
  "%?"
  "^"
  "^="
  "+"
  "+="
  "+?"
  "+|"
  "<"
  "<<"
  "<<="
  "<<?"
  "<<|"
  "<="
  "="
  "=="
  "=>"
  ">"
  ">="
  ">>"
  ">>="
  ">>?"
  "?"
  "|"
  "|="
  "|>"
  "||"
  "~"
] @operator

[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket

[
  ","
  "."
  ":"
  "::"
  ";"
] @punctuation.delimiter
