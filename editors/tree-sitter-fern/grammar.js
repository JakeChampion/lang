/**
 * @file The tree-sitter grammar of Fern. spec/grammar.ebnf is the grammar of
 * the language, and a comment gives the rule of that file for each group here.
 * @license MIT
 */
/// <reference types="tree-sitter-cli/dsl" />
// @ts-check

// The tiers of spec/grammar.ebnf from Pipe to Postfix.
const PREC = {
  assign: 0,
  lambda: 1,
  pipe: 2,
  range: 3,
  or: 4,
  and: 5,
  equal: 6,
  compare: 7,
  bitOr: 8,
  bitXor: 9,
  bitAnd: 10,
  shift: 11,
  add: 12,
  multiply: 13,
  unary: 14,
  cast: 15,
  postfix: 16,
};

const BINARY = [
  [PREC.pipe, ['|>']],
  [PREC.or, ['||']],
  [PREC.and, ['&&']],
  [PREC.equal, ['==', '!=']],
  [PREC.compare, ['<=', '>=', '<', '>']],
  [PREC.bitOr, ['|']],
  [PREC.bitXor, ['^']],
  [PREC.bitAnd, ['&']],
  [PREC.shift, ['<<|', '<<?', '>>?', '<<', '>>']],
  [PREC.add, ['+|', '-|', '+?', '-?', '+', '-']],
  [PREC.multiply, ['*|', '*?', '/?', '%?', '*', '/', '%']],
];

const PRIMITIVES = [
  'i32', 'i64', 'i16', 'u8', 'u16', 'u32', 'u64', 'usize', 'f32', 'f64',
  'f64x2', 'f32x4', 'string', 'u8x16', 'i8x16', 'u16x8', 'i16x8', 'u32x4',
  'i32x4', 'u64x2', 'i64x2',
];

const DIGITS = /[0-9](_?[0-9])*/;
const INT_SUFFIX = choice('i16', 'i32', 'i64', 'u8', 'u16', 'u32', 'u64', 'usize');

const list = (rule) => seq(rule, repeat(seq(',', rule)), optional(','));
const maybeList = (rule) => optional(list(rule));

module.exports = grammar({
  name: 'fern',

  word: ($) => $.identifier,

  extras: ($) => [/\s/, $.comment],

  supertypes: ($) => [$._expression, $._statement, $._type, $._pattern, $._declaration],

  inline: ($) => [$._name],

  // The parser follows the two readings of these until one of them fails.
  conflicts: ($) => [
    // `if c { 1 } else { 2 }` is a statement, or the left side of an operator.
    [$._expression, $._expression_statement_head],
    // `a { b: c }` is a struct literal, and `if a { … }` has a block.
    [$._expression, $.struct_expression],
    [$._expression, $.map_expression],
    [$._expression, $.unsafe_block],
    // `dyn A[]` is an array, and `dyn A[B]` has a type argument.
    [$._bound, $.generic_type],
    // `(a, b)` is a tuple until a `:` makes it the parameter of a lambda.
    [$._expression, $.qualified_name],
    [$._qualified_name, $.struct_expression],
    [$._expression, $.destructure_position],
    [$.lambda_parameters, $.tuple_expression],
    // `(): (A) => b` has the result `(A)`, or a result that is a function.
    [$._type, $.function_type],
  ],

  rules: {
    source_file: ($) => repeat($._item),

    // ------------------------------------------------- Program to ConstDecl

    _item: ($) => choice($.import, $.re_export, $.attribute, $._declaration),

    import: ($) =>
      seq('import', field('path', $.string), optional(seq('as', field('alias', $.identifier))), ';'),

    re_export: ($) =>
      seq('pub', 'use', field('path', $.string), '.', '{', list(field('name', $.identifier)), '}', ';'),

    attribute: ($) =>
      seq('@', field('name', choice('import', $.identifier)), optional(seq('(', maybeList($._attribute_argument), ')'))),
    _attribute_argument: ($) =>
      choice($.string, $.number, seq($._qualified_name, optional(seq('(', $.number, ')')))),

    _declaration: ($) =>
      choice(
        $.function_declaration,
        $.struct_declaration,
        $.enum_declaration,
        $.trait_declaration,
        $.impl_declaration,
        $.const_declaration,
        $.resource_declaration,
      ),

    visibility: ($) => seq('pub', optional(seq('(', $.identifier, ')'))),

    function_modifier: ($) => choice(seq(choice('fip', 'fbip'), optional($.number)), 'async', 'unsafe'),

    function_declaration: ($) =>
      seq(
        optional($.visibility),
        repeat($.function_modifier),
        'function',
        field('receiver', optional($.receiver)),
        field('name', $._name),
        field('type_parameters', optional($.type_parameters)),
        field('parameters', $.parameters),
        optional(seq(':', field('result', $._type))),
        choice(seq(repeat($.contract), field('body', $.block)), ';'),
      ),

    contract: ($) =>
      seq(choice('requires', 'ensures'), $._expression, optional(seq(',', $._expression))),

    receiver: ($) => seq('(', optional('own'), field('name', $._name), ':', field('type', $._type), ')'),

    type_parameters: ($) => seq('[', list($.type_parameter), ']'),
    type_parameter: ($) =>
      choice(
        seq('const', field('name', $.identifier), ':', field('type', $.primitive_type)),
        seq(field('name', $.identifier), optional(seq(':', $._bounds))),
      ),
    _bounds: ($) => choice($._bound, $.bounds),
    bounds: ($) => prec.right(1, seq($._bound, repeat1(seq('+', $._bound)))),
    _bound: ($) => choice($.named_type, $.generic_type),

    parameters: ($) => seq('(', maybeList($.parameter), ')'),
    parameter: ($) =>
      choice(
        seq(
          optional(choice('own', 'send')),
          field('name', $._name),
          optional(seq(':', field('type', $._type))),
          optional(seq('=', field('default', $._expression))),
        ),
        seq(field('pattern', $._binding_pattern), ':', field('type', $._type)),
      ),

    struct_declaration: ($) =>
      seq(
        optional($.visibility),
        optional('opaque'),
        'struct',
        field('name', $.identifier),
        field('type_parameters', optional($.type_parameters)),
        field('body', $.field_declarations),
        optional(';'),
      ),
    field_declarations: ($) => seq('{', repeat($.field_declaration), '}'),
    field_declaration: ($) =>
      seq(field('name', $._name), ':', field('type', $._type), optional(choice(',', ';'))),

    enum_declaration: ($) =>
      seq(
        optional($.visibility),
        'enum',
        field('name', $.identifier),
        field('type_parameters', optional($.type_parameters)),
        field('body', $.variants),
        optional(';'),
      ),
    variants: ($) => seq('{', maybeList($.variant), '}'),
    variant: ($) =>
      seq(
        field('name', $.identifier),
        optional(choice(seq('(', maybeList($._type), ')'), $.field_declarations)),
      ),

    trait_declaration: ($) =>
      seq(
        optional($.visibility),
        'trait',
        field('name', $.identifier),
        field('type_parameters', optional($.type_parameters)),
        optional(seq(':', $._bounds)),
        field('body', $.trait_body),
        optional(';'),
      ),
    trait_body: ($) =>
      seq('{', repeat(choice($.associated_type, $.associated_const, $.function_declaration)), '}'),
    associated_type: ($) =>
      seq('type', field('name', $.identifier), optional(choice(seq(':', $._bounds), seq('=', field('type', $._type)))), ';'),
    associated_const: ($) =>
      seq('const', field('name', $.identifier), ':', field('type', $._type), optional(seq('=', field('value', $._expression))), ';'),

    impl_declaration: ($) =>
      seq(
        optional($.visibility),
        'impl',
        field('type_parameters', optional($.type_parameters)),
        field('trait', $._bound),
        'for',
        field('type', $._type),
        field('body', $.impl_body),
        optional(';'),
      ),
    impl_body: ($) =>
      seq('{', repeat(choice($.associated_type, $.associated_const, $.attribute, $.function_declaration)), '}'),

    const_declaration: ($) =>
      seq(
        optional($.visibility),
        'const',
        field('name', $.identifier),
        optional(seq(':', field('type', $._type))),
        '=',
        field('value', $._expression),
        ';',
      ),

    resource_declaration: ($) => seq(optional($.visibility), 'resource', field('name', $.identifier), ';'),

    // ------------------------------------------------------ Type to TypeArg

    _type: ($) =>
      choice(
        $.dyn_type,
        $.function_type,
        $.tuple_type,
        $.slice_type,
        $.array_type,
        $.owned_type,
        $.borrowed_type,
        $.primitive_type,
        $.named_type,
        $.generic_type,
        $.associated_type_path,
      ),

    dyn_type: ($) => prec.right(seq('dyn', $._bounds)),
    function_type: ($) =>
      prec.dynamic(1, prec.right(seq(optional('once'), field('parameters', $.tuple_type), '=>', field('result', $._type)))),
    // The types of a tuple, or the parameters of a function type. `()` is the
    // unit type.
    tuple_type: ($) => seq('(', maybeList($._type_slot), ')'),
    // `T: Bound` is a slot of the type of a receiver only.
    _type_slot: ($) =>
      seq(optional(seq(optional('own'), field('name', $._name), ':')), choice($._type, $.bounds)),
    slice_type: ($) => seq('[', $._type_slot, ']'),
    // A name is an element here too, because a `[` after it can also start its
    // type arguments.
    array_type: ($) => prec(PREC.postfix, seq(choice($._type, $.named_type), '[', ']')),
    owned_type: ($) => prec.right(seq('own', $._type)),
    borrowed_type: ($) => prec.right(seq('borrow', $.named_type)),
    primitive_type: (_) => choice(...PRIMITIVES),
    named_type: ($) =>
      prec.right(seq(optional(seq(field('module', $._name), '.')), field('name', choice($._name, alias('Map', $.identifier))))),
    generic_type: ($) => seq($.named_type, $.type_arguments),
    associated_type_path: ($) => prec(PREC.postfix, seq($._type, '::', field('name', $.identifier))),
    type_arguments: ($) => seq('[', list($._type_argument), ']'),
    _type_argument: ($) =>
      choice($._type_slot, $.number, seq(field('name', $.identifier), '=', $._type)),

    // --------------------------------------------------- Block to LocalFunc

    // The last `if` or `match` of a block is its value, and not a statement.
    block: ($) =>
      choice(
        seq('{', repeat($._statement), '}'),
        prec.dynamic(2, seq('{', repeat($._statement), field('value', $._expression), '}')),
      ),

    _statement: ($) =>
      choice(
        $.expression_statement,
        $.assignment_statement,
        $.labeled_statement,
        $.while_statement,
        $.loop_statement,
        $.for_statement,
        $.let_statement,
        $.const_declaration,
        $.return_statement,
        $.break_statement,
        $.continue_statement,
        $.defer_statement,
        $.function_declaration,
      ),

    expression_statement: ($) =>
      choice(seq($._expression, ';'), prec.dynamic(1, seq($._expression_statement_head, optional(';')))),
    _expression_statement_head: ($) =>
      choice($.block, $.unsafe_block, $.if_expression, $.match_expression),

    assignment_statement: ($) => seq($.assignment, ';'),
    assignment: ($) =>
      prec.right(
        PREC.assign,
        seq(
          field('left', $._expression),
          field('operator', choice('=', '+=', '-=', '*=', '/=', '%=', '&=', '|=', '^=', '<<=', '>>=')),
          field('right', choice($._expression, $.assignment)),
        ),
      ),

    labeled_statement: ($) =>
      seq(field('label', $.identifier), ':', choice($.while_statement, $.loop_statement, $.for_statement)),
    while_statement: ($) => seq('while', field('condition', $._expression), field('body', $.block)),
    loop_statement: ($) => seq('loop', field('body', $.block)),
    for_statement: ($) =>
      seq(
        'for',
        field('pattern', choice($._name, $._binding_pattern)),
        'in',
        field('value', $._expression),
        field('body', $.block),
      ),

    let_statement: ($) =>
      seq(
        'let',
        field('pattern', $._patterns),
        optional(seq(':', field('type', $._type))),
        '=',
        field('value', $._expression),
        optional(seq('else', field('else', $.block))),
        ';',
      ),

    return_statement: ($) => seq('return', optional($._expression), ';'),
    break_statement: ($) => seq('break', optional(field('label', $.identifier)), ';'),
    continue_statement: ($) => seq('continue', optional(field('label', $.identifier)), ';'),
    defer_statement: ($) =>
      seq(choice('defer', 'errdefer'), choice(prec(1, $.block), seq(choice($._expression, $.assignment), ';'))),

    // ------------------------------------------------- Pattern to QualName

    _patterns: ($) => choice($._pattern, $.or_pattern),
    or_pattern: ($) => seq($._pattern, repeat1(seq('|', $._pattern))),
    _pattern: ($) =>
      choice(
        $.at_pattern,
        $.struct_pattern,
        $.tuple_pattern,
        $.variant_pattern,
        $.range_pattern,
        $._literal_pattern,
        $._qualified_name,
      ),
    at_pattern: ($) => seq(field('name', $._name), '@', $._pattern),
    struct_pattern: ($) =>
      seq(
        field('type', $._qualified_name),
        '{',
        optional(choice($.rest, seq($.field_pattern, repeat(seq(',', $.field_pattern)), optional(seq(',', optional($.rest)))))),
        '}',
      ),
    rest: (_) => '..',
    field_pattern: ($) => seq(field('name', $._name), optional(seq(':', $._pattern))),
    tuple_pattern: ($) => seq('(', list($._pattern), ')'),
    variant_pattern: ($) => seq(field('name', $._qualified_name), '(', maybeList($._pattern), ')'),
    _literal_pattern: ($) =>
      choice($.negative_number, $.number, $.float, $.string, $.character, $.byte, $.boolean),
    negative_number: ($) => seq('-', choice($.number, $.float)),
    range_pattern: ($) => {
      const bound = choice($._literal_pattern, $._qualified_name);
      return seq(bound, choice('..=', '..'), bound);
    },

    // The patterns of a binding that always agrees.
    _binding_pattern: ($) =>
      choice($.destructure_list, $.struct_pattern, alias($._binding_at, $.at_pattern)),
    _binding_at: ($) => seq(field('name', $._name), '@', choice($.destructure_list, $.struct_pattern)),
    destructure_list: ($) => seq('(', list($.destructure_position), ')'),
    destructure_position: ($) => choice($._name, $.destructure_list),

    _qualified_name: ($) => choice($._name, $.qualified_name),
    qualified_name: ($) =>
      prec.left(seq(choice($.primitive_type, $._name), repeat1(seq('.', $.identifier)))),

    // ----------------------------------------------------- Expr to LitField

    _expression: ($) =>
      choice(
        $.binary_expression,
        $.range_expression,
        $.unary_expression,
        $.cast_expression,
        $.call_expression,
        $.index_expression,
        $.slice_expression,
        $.type_application,
        alias($._array_type, $.array_type),
        $.field_expression,
        $.try_expression,
        $.map_expression,
        $.struct_expression,
        $.unsafe_block,
        $.if_expression,
        $.match_expression,
        $.lambda_expression,
        $.parenthesized_expression,
        $.tuple_expression,
        $.array_expression,
        $.block,
        $.primitive_type,
        $._name,
        alias(choice('Map', 'unsafe'), $.identifier),
        $.number,
        $.float,
        $.string,
        $.format_string,
        $.character,
        $.byte,
        $.boolean,
      ),

    binary_expression: ($) =>
      choice(
        ...BINARY.map(([tier, operators]) =>
          prec.left(
            tier,
            seq(
              field('left', $._expression),
              field('operator', operators.length > 1 ? choice(...operators) : operators[0]),
              field('right', $._expression),
            ),
          ),
        ),
      ),
    range_expression: ($) =>
      prec.left(PREC.range, seq(field('start', $._expression), choice('..=', '..'), field('end', $._expression))),
    unary_expression: ($) => prec(PREC.unary, seq(field('operator', choice('-', '!', '~')), $._expression)),
    cast_expression: ($) =>
      prec.left(PREC.cast, seq(field('value', $._expression), 'as', optional('?'), field('type', $._type))),

    call_expression: ($) =>
      prec(PREC.postfix, seq(field('function', $._expression), field('arguments', $.arguments))),
    arguments: ($) => seq('(', maybeList(choice($.named_argument, $._expression)), ')'),
    named_argument: ($) => seq(field('name', $.identifier), '=', field('value', $._expression)),
    index_expression: ($) =>
      prec(PREC.postfix, seq(field('value', $._expression), '[', field('index', $._expression), ']')),
    slice_expression: ($) =>
      prec(
        PREC.postfix,
        seq(
          field('value', $._expression),
          '[',
          field('start', optional($._expression)),
          ':',
          field('end', optional($._expression)),
          ']',
        ),
      ),
    // The type arguments of a function. An argument that has the form of an
    // expression is one here, so `f[A](x)` is a call of an index expression.
    type_application: ($) =>
      prec(
        PREC.postfix,
        seq(
          field('function', $._expression),
          '[',
          choice(
            seq($._expression, ',', maybeList($._type_or_expression)),
            seq($._type_only, optional(seq(',', maybeList($._type_or_expression)))),
          ),
          ']',
        ),
      ),
    _type_or_expression: ($) => choice($._expression, $._type_only),
    _type_only: ($) => choice($.dyn_type, alias($._function_type, $.function_type)),
    _function_type: ($) =>
      seq(field('parameters', choice($.parenthesized_expression, $.tuple_expression)), '=>', field('result', $._type)),
    _array_type: ($) => prec(PREC.postfix, seq($._expression, '[', ']')),
    field_expression: ($) =>
      prec(
        PREC.postfix,
        seq(field('value', $._expression), '.', field('name', choice($.identifier, alias($._tuple_index, $.number)))),
      ),
    _tuple_index: (_) => token(prec(1, /[0-9]+/)),
    try_expression: ($) => prec(PREC.postfix, seq($._expression, '?')),

    map_expression: ($) => seq('Map', '{', maybeList($.map_entry), '}'),
    map_entry: ($) => seq(field('key', $._expression), ':', field('value', $._expression)),
    struct_expression: ($) =>
      prec.dynamic(
        -1,
        seq(
          field('type', choice($.identifier, $.field_expression, $.index_expression, $.type_application)),
          '{',
          maybeList(choice($.field_value, $.struct_base)),
          '}',
        ),
      ),
    field_value: ($) => seq(field('name', $._name), ':', field('value', $._expression)),
    struct_base: ($) => seq(choice('...', '..'), $._expression),

    unsafe_block: ($) => seq('unsafe', $.block),
    if_expression: ($) =>
      prec.right(
        seq(
          'if',
          field('condition', choice($._expression, $.let_condition)),
          field('then', $.block),
          optional(seq('else', field('else', choice($.if_expression, $.block)))),
        ),
      ),
    let_condition: ($) => seq('let', field('pattern', $._patterns), '=', field('value', $._expression)),
    match_expression: ($) =>
      seq('match', field('value', $._expression), field('body', $.match_arms)),
    match_arms: ($) => seq('{', maybeList($.match_arm), '}'),
    match_arm: ($) =>
      seq(
        field('pattern', $._patterns),
        optional(seq('when', field('guard', $._expression))),
        '=>',
        field('value', $._expression),
      ),

    lambda_expression: ($) =>
      prec.right(
        PREC.lambda,
        seq(
          optional('once'),
          field('parameters', $.lambda_parameters),
          optional(seq(':', field('result', $._type))),
          '=>',
          field('body', $._expression),
        ),
      ),
    lambda_parameters: ($) => seq('(', maybeList(alias($._lambda_parameter, $.parameter)), ')'),
    _lambda_parameter: ($) =>
      seq(
        choice(seq(optional('own'), field('name', $._name)), field('pattern', $._binding_pattern)),
        ':',
        field('type', $._type),
      ),

    parenthesized_expression: ($) => seq('(', $._expression, ')'),
    tuple_expression: ($) =>
      seq('(', optional(seq($._expression, ',', optional(list($._expression)))), ')'),
    array_expression: ($) => seq('[', maybeList($._expression), ']'),

    // ------------------------------------------------------------- terminals

    // The lexer reads these words as names. The grammar gives a meaning to them
    // in some places only.
    _name: ($) =>
      choice(
        $.identifier,
        alias(
          choice('own', 'send', 'borrow', 'once', 'async', 'fip', 'fbip', 'opaque', 'resource', 'requires', 'ensures'),
          $.identifier,
        ),
      ),

    identifier: (_) => /[A-Za-z_][A-Za-z0-9_]*/,
    boolean: (_) => choice('true', 'false'),

    number: (_) =>
      token(
        seq(
          choice(DIGITS, /0[xX][0-9a-fA-F](_?[0-9a-fA-F])*/, /0[bB][01](_?[01])*/, /0[oO][0-7](_?[0-7])*/),
          optional(INT_SUFFIX),
        ),
      ),
    float: (_) =>
      token(
        choice(
          seq(DIGITS, '.', DIGITS, optional(seq(/[eE][+-]?/, DIGITS)), optional(choice('f32', 'f64'))),
          seq(DIGITS, /[eE][+-]?/, DIGITS, optional(choice('f32', 'f64'))),
          seq(DIGITS, choice('f32', 'f64')),
        ),
      ),

    string: ($) => seq('"', repeat(choice($.string_content, $.escape_sequence)), token.immediate('"')),
    string_content: (_) => token.immediate(prec(1, /[^"\\\n]+/)),
    escape_sequence: (_) => token.immediate(/\\([ntr0\\"']|x[0-9a-fA-F]{2}|u\{[0-9a-fA-F]{1,6}\})/),

    format_string: ($) =>
      seq(
        'f"',
        repeat(choice(alias($._format_content, $.string_content), $.escape_sequence, $.brace_escape, $.interpolation)),
        token.immediate('"'),
      ),
    _format_content: (_) => token.immediate(prec(1, /[^"\\\n{}]+/)),
    brace_escape: (_) => token.immediate(prec(1, choice('{{', '}}'))),
    interpolation: ($) => seq(token.immediate('{'), $._expression, '}'),

    character: (_) => token(seq("'", choice(/[^'\\\n]/, /\\([ntr0\\"']|x[0-9a-fA-F]{2}|u\{[0-9a-fA-F]{1,6}\})/), "'")),
    byte: (_) => token(seq("b'", choice(/[^'\\\n]/, /\\([ntr0\\"']|x[0-9a-fA-F]{2})/), "'")),

    comment: (_) => token(seq('//', /[^\n]*/)),
  },
});
