(function_declaration body: (_) @function.inner) @function.outer
(lambda_expression body: (_) @function.inner) @function.outer

(struct_declaration body: (_) @class.inner) @class.outer
(enum_declaration body: (_) @class.inner) @class.outer
(trait_declaration body: (_) @class.inner) @class.outer
(impl_declaration body: (_) @class.inner) @class.outer

(parameter) @parameter.inner
(arguments (_) @parameter.inner)

(comment) @comment.inner
(comment)+ @comment.outer
