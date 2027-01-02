[
  (function_declaration)
  (lambda_expression)
  (block)
  (match_arm)
  (for_statement)
  (if_expression)
] @local.scope

(parameter name: (identifier) @local.definition.parameter)
(receiver name: (identifier) @local.definition.parameter)
(let_statement pattern: (identifier) @local.definition.var)
(for_statement pattern: (identifier) @local.definition.var)
(destructure_position (identifier) @local.definition.var)
(tuple_pattern (identifier) @local.definition.var)
(variant_pattern (identifier) @local.definition.var
  (#match? @local.definition.var "^[a-z_]"))
(at_pattern name: (identifier) @local.definition.var)
(field_pattern name: (identifier) @local.definition.var)
(function_declaration name: (identifier) @local.definition.function)

(identifier) @local.reference
