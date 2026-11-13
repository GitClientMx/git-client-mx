// Een lege regel direct na de `{` van een functiedeclaratie of methode. padded-blocks
// kan dit niet: dat geldt voor élk blok (ook `if` en `for`) en eist er dan ook een
// vóór de `}`. Arrows en functie-expressies vallen erbuiten; een callback met een lege
// eerste regel is ruis.

export default {
  meta: {
    type: 'layout',
    fixable: 'whitespace',
    schema: [],
    messages: { blank: 'Leave a blank line after the opening brace of a function.' },
  },

  create(context) {
    const sourceCode = context.sourceCode;
    const eol = sourceCode.text.includes('\r\n') ? '\r\n' : '\n';

    function check(body) {

      // Geen body (een overload, een abstracte methode) of een lege `{}`: niets om ruimte voor te laten.
      if (body?.type !== 'BlockStatement' || (body.body.length === 0 && sourceCode.getCommentsInside(body).length === 0)) {
        return;
      }

      const brace = sourceCode.getFirstToken(body);
      const first = sourceCode.getTokenAfter(brace, { includeComments: true });

      // Op dezelfde regel als de `{` is het werk van brace-style; die splitst eerst,
      // en bij de volgende ronde van --fix komt deze regel aan bod.
      if (first.loc.start.line !== brace.loc.end.line + 1) {
        return;
      }

      context.report({
        loc: brace.loc,
        messageId: 'blank',
        fix: (fixer) => fixer.insertTextAfter(brace, eol),
      });
    }

    return {
      FunctionDeclaration: (node) => check(node.body),
      MethodDefinition: (node) => check(node.value.body),
    };
  },
};
