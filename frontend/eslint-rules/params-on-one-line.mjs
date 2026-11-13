// Parameters van een functie op één regel zolang die regel binnen `maxLength` blijft,
// en anders één per regel. Geen kernregel doet dit: function-paren-newline haalt alleen
// de regeleinden direct na `(` en vóór `)` weg, en laat de parameters ertussen staan.

const FUNCTIONS = [
  'FunctionDeclaration',
  'FunctionExpression',
  'ArrowFunctionExpression',
  'TSDeclareFunction',
  'TSEmptyBodyFunctionExpression',
  'TSMethodSignature',
  'TSFunctionType',
  'TSCallSignatureDeclaration',
  'TSConstructSignatureDeclaration',
  'TSConstructorType',
];

// Splitsen alleen bij een signatuur die de regel draagt. Een callback midden in een
// lange expressie uit elkaar trekken (`.some((\n  param,\n) => …)`) maakt het slechter:
// de regel is dan lang door wat eromheen staat, niet door de parameters.
const SIGNATURES = ['FunctionDeclaration', 'TSDeclareFunction', 'TSMethodSignature', 'TSCallSignatureDeclaration', 'TSConstructSignatureDeclaration'];
const NAMED = ['MethodDefinition', 'TSAbstractMethodDefinition', 'PropertyDefinition', 'VariableDeclarator'];

function isSignature(node) {

  return SIGNATURES.includes(node.type) || NAMED.includes(node.parent?.type) || (node.parent?.type === 'Property' && node.parent.method);
}

// Een gewone parameter met decorators (`@Param('id') id: string`) begint in typescript-estree
// pas ná de decorators; een parameter property (`@Inject(X) private x: X`) begint er wel mee.
// Zonder de decorators erbij wordt het `(` van `@Param(` aangezien voor het begin van de lijst,
// telt de lengte ze niet mee, en vallen ze bij samenvoegen en splitsen weg.
function head(param) {

  return param.decorators?.[0] ?? param;
}

export default {
  meta: {
    type: 'layout',
    fixable: 'whitespace',
    schema: [{ type: 'object', properties: { maxLength: { type: 'integer' } }, additionalProperties: false }],
    messages: {
      join: 'Put the parameters on one line; it fits within {{maxLength}} characters.',
      split: 'Put each parameter on its own line; on one line this exceeds {{maxLength}} characters.',
    },
  },

  create(context) {
    const sourceCode = context.sourceCode;
    const maxLength = context.options[0]?.maxLength ?? 300;
    // De fix volgt het regeleinde van het bestand; een los \n in een CRLF-bestand
    // levert gemengde regeleinden op.
    const eol = sourceCode.text.includes('\r\n') ? '\r\n' : '\n';
    const textOf = (param) => sourceCode.text.slice(head(param).range[0], param.range[1]);

    // Te lang op één regel: terug naar één parameter per regel, met een komma erachter,
    // zoals de lijsten stonden voordat ze samengevoegd werden.
    function split(node, params, open, close) {

      const line = sourceCode.lines[open.loc.start.line - 1];
      const indent = /^\s*/.exec(line)[0];
      const before = line.slice(0, open.loc.end.column);
      const after = indent + line.slice(close.loc.start.column);

      // Blijft de regel ervoor of erna alsnog te lang, dan helpt splitsen niet; dan ligt
      // het aan iets anders op die regel.
      if (line.length <= maxLength || before.length > maxLength || after.length > maxLength) {
        return;
      }

      // Een functietype ín een parameter (`cb: (file: string) => boolean`) is niet de
      // lijst die te lang is; de omringende functie splitst, en daarna past deze wel.
      const inParam = (param) => head(param).range[0] <= node.range[0] && node.range[1] <= param.range[1];
      const enclosing = sourceCode.getAncestors(node).some((ancestor) => FUNCTIONS.includes(ancestor.type) && (ancestor.params ?? []).some(inParam));

      if (enclosing || !isSignature(node)) {
        return;
      }

      const inner = `${indent}  `;
      const text = `${eol}${params.map((param) => inner + textOf(param) + ',').join(eol)}${eol}${indent}`;

      context.report({
        node,
        loc: { start: open.loc.start, end: close.loc.end },
        messageId: 'split',
        data: { maxLength },
        fix: (fixer) => fixer.replaceTextRange([open.range[1], close.range[0]], text),
      });
    }

    function check(node) {

      const params = node.params ?? node.parameters ?? [];

      if (params.length === 0) {
        return;
      }

      const open = sourceCode.getTokenBefore(head(params[0]), { filter: (token) => token.value === '(' });
      let close = sourceCode.getTokenAfter(params.at(-1));

      if (close?.value === ',') {
        close = sourceCode.getTokenAfter(close);
      }

      // Een arrow met één parameter zonder haakjes, of een vorm die we niet kennen.
      if (open === null || close?.value !== ')') {
        return;
      }

      // Een parameter die zelf over meerdere regels loopt (een objecttype, een arrow als
      // standaardwaarde) wordt niet platgeslagen, en commentaar zou bij het samenvoegen
      // van plek veranderen of een regel wegcommentariëren. Een decorator op een eigen regel
      // boven zijn parameter telt ook als meerdere regels.
      if (params.some((param) => head(param).loc.start.line !== param.loc.end.line) || sourceCode.getCommentsInside({ range: [open.range[0], close.range[1]] }).length > 0) {
        return;
      }

      if (open.loc.start.line === close.loc.end.line) {
        split(node, params, open, close);

        return;
      }

      const joined = `(${params.map(textOf).join(', ')})`;
      const before = sourceCode.lines[open.loc.start.line - 1].slice(0, open.loc.start.column);
      const after = sourceCode.lines[close.loc.end.line - 1].slice(close.loc.end.column);

      if ((before + joined + after).length > maxLength) {
        return;
      }

      context.report({
        node,
        loc: { start: open.loc.start, end: close.loc.end },
        messageId: 'join',
        data: { maxLength },
        fix: (fixer) => fixer.replaceTextRange([open.range[0], close.range[1]], joined),
      });
    }

    return Object.fromEntries(FUNCTIONS.map((type) => [type, check]));
  },
};
