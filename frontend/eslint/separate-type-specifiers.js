/**
 * Keeps type imports and exports on their own line.
 *
 * `import { Button, type ButtonProps } from '…'` becomes
 * `import { Button } from '…'` plus `import type { ButtonProps } from '…'`,
 * and `export { Button, type ButtonProps }` becomes `export { Button }` plus
 * `export type { ButtonProps }`, with or without a `from`. A declaration
 * whose names are all types becomes a single `import type` or `export type`.
 * When a type declaration of the same kind from the same module already
 * exists, the names join it rather than starting a second one.
 */

function specifierText(sourceCode, specifier) {
  return sourceCode.getText(specifier).replace(/^type\s+/, '');
}

const KINDS = {
  ImportDeclaration: { keyword: 'import', kind: 'importKind', named: 'ImportSpecifier' },
  ExportNamedDeclaration: { keyword: 'export', kind: 'exportKind', named: 'ExportSpecifier' },
};

export default {
  meta: {
    type: 'suggestion',
    docs: {
      description:
        'Import and export types with `import type { … }` and `export type { … }`, never an inline `type` qualifier.',
    },
    fixable: 'code',
    schema: [],
    messages: {
      inline: 'Move {{ names }} to an `{{ keyword }} type { … }`.',
    },
  },
  create(context) {
    const sourceCode = context.sourceCode;

    function check(node) {
      const { keyword, kind, named } = KINDS[node.type];
      if (node[kind] === 'type') return;
      const types = node.specifiers.filter((s) => s.type === named && s[kind] === 'type');
      if (types.length === 0) return;
      const values = node.specifiers.filter((s) => !types.includes(s));
      const from = node.source ? ` from ${sourceCode.getText(node.source)}` : '';
      const typeNames = types.map((s) => specifierText(sourceCode, s));

      context.report({
        node,
        messageId: 'inline',
        data: { names: typeNames.join(', '), keyword },
        fix(fixer) {
          const existing = node.parent.body.find(
            (other) =>
              other.type === node.type &&
              other[kind] === 'type' &&
              other.specifiers.length > 0 &&
              other.specifiers.every((s) => s.type === named) &&
              (other.source?.value ?? null) === (node.source?.value ?? null),
          );

          const fixes = [];
          let typeLine = null;
          if (existing) {
            const last = existing.specifiers.at(-1);
            fixes.push(fixer.insertTextAfter(last, `, ${typeNames.join(', ')}`));
          } else {
            typeLine = `${keyword} type { ${typeNames.join(', ')} }${from};`;
          }

          if (values.length === 0) {
            if (typeLine) {
              fixes.push(fixer.replaceText(node, typeLine));
            } else {
              const end = sourceCode.text[node.range[1]] === '\n' ? 1 : 0;
              fixes.push(fixer.removeRange([node.range[0], node.range[1] + end]));
            }
            return fixes;
          }

          const defaults = values.filter((s) => s.type !== named);
          const plain = values.filter((s) => s.type === named);
          const parts = defaults.map((s) => sourceCode.getText(s));
          if (plain.length > 0) {
            parts.push(`{ ${plain.map((s) => sourceCode.getText(s)).join(', ')} }`);
          }
          const valueLine = `${keyword} ${parts.join(', ')}${from};`;
          fixes.push(fixer.replaceText(node, typeLine ? `${valueLine}\n${typeLine}` : valueLine));
          return fixes;
        },
      });
    }

    return { ImportDeclaration: check, ExportNamedDeclaration: check };
  },
};
