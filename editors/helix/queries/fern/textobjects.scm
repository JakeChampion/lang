(function_declaration body: (_) @function.inside) @function.around
(lambda_expression body: (_) @function.inside) @function.around

(struct_declaration body: (_) @class.inside) @class.around
(enum_declaration body: (_) @class.inside) @class.around
(trait_declaration body: (_) @class.inside) @class.around
(impl_declaration body: (_) @class.inside) @class.around

(parameter) @parameter.inside
(arguments (_) @parameter.inside)

(comment) @comment.inside
(comment)+ @comment.around
