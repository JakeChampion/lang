(function_declaration
  (visibility)? @context
  "function" @context
  name: (identifier) @name) @item

(struct_declaration
  (visibility)? @context
  "struct" @context
  name: (identifier) @name) @item

(enum_declaration
  (visibility)? @context
  "enum" @context
  name: (identifier) @name) @item

(trait_declaration
  (visibility)? @context
  "trait" @context
  name: (identifier) @name) @item

(impl_declaration
  "impl" @context
  trait: (_) @name
  "for" @context
  type: (_) @name) @item

(const_declaration
  (visibility)? @context
  "const" @context
  name: (identifier) @name) @item

(field_declaration name: (identifier) @name) @item
(variant name: (identifier) @name) @item
