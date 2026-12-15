// Local lint rule for the house style in docs/BRIEF.md section 0.2:
// "One function parameter per line when a function has more than one parameter."
export const oneParamPerLine = {
  meta: {
    type: 'layout',
    fixable: 'whitespace',
    schema: [],
    messages: {
      split: 'Put each parameter on its own line when a function has more than one.',
    },
  },
  create(context)
  {
    const sourceCode = context.sourceCode;

    const check = (node) =>
    {
      const params = node.params;

      if (params.length < 2)
      {
        return;
      }

      // Already fine when every parameter starts on a different line from the one before it.
      const openParen = sourceCode.getTokenBefore(params[0]);
      const lastParam = params[params.length - 1];
      const closeParen = sourceCode.getTokenAfter(lastParam, (token) => token.value === ')');
      const sameLine = params.some((
        param,
        idx,
      ) =>
      {
        const previousEnd = idx === 0 ? openParen.loc.end.line : params[idx - 1].loc.end.line;

        return param.loc.start.line === previousEnd;
      });

      if (!sameLine)
      {
        return;
      }

      context.report({
        node,
        messageId: 'split',
        fix(fixer)
        {
          const lineText = sourceCode.lines[node.loc.start.line - 1];
          const baseIndent = lineText.match(/^\s*/)[0];
          const paramIndent = `${baseIndent}  `;
          const edits = [];

          for (const param of params)
          {
            const previousToken = sourceCode.getTokenBefore(param, { includeComments: true });

            edits.push(fixer.replaceTextRange([previousToken.range[1], param.range[0]], `\n${paramIndent}`));
          }

          const afterLast = sourceCode.getTokenBefore(closeParen, { includeComments: true });
          const trailing = afterLast.value === ',' ? '' : ',';

          edits.push(fixer.replaceTextRange([afterLast.range[1], closeParen.range[0]], `${trailing}\n${baseIndent}`));

          return edits;
        },
      });
    };

    return {
      FunctionDeclaration: check,
      FunctionExpression: check,
      ArrowFunctionExpression: check,
      TSDeclareFunction: check,
    };
  },
};
