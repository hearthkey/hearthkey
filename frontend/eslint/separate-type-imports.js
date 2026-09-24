/**
 * Keeps type imports on their own line.
 *
 * `import { Button, type ButtonProps } from '…'` becomes
 * `import { Button } from '…'` plus `import type { ButtonProps } from '…'`,
 * and a declaration whose names are all types becomes a single
 * `import type { … }`. When a type import from the same module already
 * exists, the names join it rather than starting a second one.
 */

function specifierText(sourceCode, specifier) {
  return sourceCode.getText(specifier).replace(/^type\s+/, '');
}

export default {
  meta: {
    type: 'suggestion',
    docs: {
      description: 'Import types with `import type { … }`, never an inline `type` qualifier.',
    },
    fixable: 'code',
    schema: [],
    messages: {
      inline: 'Move {{ names }} to an `import type { … }` from the same module.',
    },
  },
  create(context) {
    const sourceCode = context.sourceCode;
    return {
      ImportDeclaration(node) {
        if (node.importKind === 'type') return;
        const types = node.specifiers.filter(
          (s) => s.type === 'ImportSpecifier' && s.importKind === 'type',
        );
        if (types.length === 0) return;
        const values = node.specifiers.filter((s) => !types.includes(s));
        const source = sourceCode.getText(node.source);

        context.report({
          node,
          messageId: 'inline',
          data: { names: types.map((s) => specifierText(sourceCode, s)).join(', ') },
          fix(fixer) {
            const typeNames = types.map((s) => specifierText(sourceCode, s));
            const existing = node.parent.body.find(
              (other) =>
                other.type === 'ImportDeclaration' &&
                other.importKind === 'type' &&
                other.source.value === node.source.value &&
                other.specifiers.every((s) => s.type === 'ImportSpecifier'),
            );

            const fixes = [];
            let typeImport = null;
            if (existing) {
              const last = existing.specifiers.at(-1);
              fixes.push(fixer.insertTextAfter(last, `, ${typeNames.join(', ')}`));
            } else {
              typeImport = `import type { ${typeNames.join(', ')} } from ${source};`;
            }

            if (values.length === 0) {
              if (typeImport) {
                fixes.push(fixer.replaceText(node, typeImport));
              } else {
                const end = sourceCode.text[node.range[1]] === '\n' ? 1 : 0;
                fixes.push(fixer.removeRange([node.range[0], node.range[1] + end]));
              }
              return fixes;
            }

            const defaults = values.filter((s) => s.type !== 'ImportSpecifier');
            const named = values.filter((s) => s.type === 'ImportSpecifier');
            const parts = defaults.map((s) => sourceCode.getText(s));
            if (named.length > 0) {
              parts.push(`{ ${named.map((s) => sourceCode.getText(s)).join(', ')} }`);
            }
            const valueImport = `import ${parts.join(', ')} from ${source};`;
            fixes.push(
              fixer.replaceText(node, typeImport ? `${valueImport}\n${typeImport}` : valueImport),
            );
            return fixes;
          },
        });
      },
    };
  },
};
