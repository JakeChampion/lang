(function_declaration name: (identifier) @name) @definition.function
(function_declaration receiver: (receiver) name: (identifier) @name) @definition.method
(struct_declaration name: (identifier) @name) @definition.class
(enum_declaration name: (identifier) @name) @definition.class
(trait_declaration name: (identifier) @name) @definition.interface
(const_declaration name: (identifier) @name) @definition.constant
(call_expression function: (identifier) @name) @reference.call
(call_expression function: (field_expression name: (identifier) @name)) @reference.call
