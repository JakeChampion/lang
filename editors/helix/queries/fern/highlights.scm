; A later pattern is stronger than an earlier one.

(identifier) @variable

(comment) @comment

; Literals
(string) @string
(format_string) @string
(escape_sequence) @constant.character.escape
(brace_escape) @constant.character.escape
(character) @constant.character
(byte) @constant.character
(number) @constant.numeric
(float) @constant.numeric.float
(boolean) @constant.builtin.boolean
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
(named_type module: (identifier) @namespace)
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
(field_declaration name: (identifier) @variable.other.member)
(parameter name: (identifier) @variable.parameter)
(receiver name: (identifier) @variable.parameter)
((identifier) @variable.builtin
  (#eq? @variable.builtin "self"))
(import alias: (identifier) @namespace)
(labeled_statement label: (identifier) @label)
(break_statement label: (identifier) @label)
(continue_statement label: (identifier) @label)

; Members, calls and functions
(field_expression name: (identifier) @variable.other.member)
(field_value name: (identifier) @variable.other.member)
(field_pattern name: (identifier) @variable.other.member)
(named_argument name: (identifier) @variable.parameter)
(call_expression function: (identifier) @function)
(call_expression function: (index_expression value: (identifier) @function))
(call_expression function: (type_application function: (identifier) @function))
(call_expression function: (field_expression name: (identifier) @function.method))
((call_expression function: (identifier) @constructor)
  (#match? @constructor "^[A-Z]"))
((call_expression function: (field_expression name: (identifier) @constructor))
  (#match? @constructor "^[A-Z]"))
(variant_pattern name: (identifier) @constructor)
(variant_pattern name: (qualified_name (identifier) @namespace (identifier) @constructor .))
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
] @keyword.storage.modifier

(function_modifier) @keyword.storage.modifier

"function" @keyword.function

[
  "import"
  "use"
] @keyword.control.import

[
  "if"
  "else"
] @keyword.control.conditional

[
  "while"
  "loop"
  "break"
  "continue"
] @keyword.control.repeat

(for_statement ["for" "in"] @keyword.control.repeat)

[
  "return"
  "defer"
  "errdefer"
] @keyword.control.return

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
