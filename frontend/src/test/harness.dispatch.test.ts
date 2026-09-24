import * as ts from 'typescript';
import { describe, expect, it } from 'vitest';
// Raw source text, not the compiled module: this reads the dispatcher's code
// to check its shape, not its behaviour, and never executes it.
import harnessSource from './harness.tsx?raw';

/**
 * `fakeApi`'s dispatcher (`handle` in harness.tsx) is one long, ordered chain
 * of `if` statements that each `return` a response: the first one whose
 * condition matches wins, and a later condition for the same method and path
 * never runs, silently. That is exactly the shape of bug six branches shipped
 * at once during the fold-in (a duplicate handler for a route, caught only by
 * TypeScript flagging something else nearby): with two branches for the same
 * request, one of them is always dead code.
 *
 * A runtime guard that notices "more than one handler matched" is not
 * possible without changing that shape: the function returns as soon as the
 * first match runs, so a later condition for the same request is never even
 * evaluated, let alone counted. Detecting it would mean either running every
 * matching branch's side effects (corrupting the fake state) or splitting
 * every condition from its body so all of them can be tested before any of
 * them runs — i.e. rewriting the 1000+ line chain, which this fix is
 * explicitly not to do.
 *
 * So this checks the same thing statically instead: parse harness.tsx, find
 * `handle`, and within each block of it (the top level, and each nested block
 * an `if` opens) look for sibling `if`s whose condition names the same
 * literal method and path/rest. Two such siblings are precisely a duplicate
 * handler for one request. This only recognises the literal
 * `p === '...'` / `rest === '...'` (optionally with `method === '...'`) shape
 * that the great majority of routes use; a handler gated only by a regex
 * capture (`cli[2] === '/approve'`) or by `p.startsWith(...)` is not checked,
 * since a literal comparison is what actually gets copy-pasted by accident.
 */

function findHandleFunction(sourceFile: ts.SourceFile): ts.FunctionDeclaration {
  let handleFn: ts.FunctionDeclaration | undefined;
  const find = (node: ts.Node) => {
    if (ts.isFunctionDeclaration(node) && node.name?.text === 'handle') {
      handleFn = node;
      return;
    }
    ts.forEachChild(node, find);
  };
  find(sourceFile);
  if (!handleFn?.body) throw new Error('could not find a `function handle(...) {...}` to check');
  return handleFn;
}

/** A literal `p === '...'` / `rest === '...'` check, with `method === '...'` if the condition has one. */
function routeLiteral(conditionText: string): { method: string; path: string } | null {
  const pathMatch = /\b(?:p|rest)\s*===\s*'([^']*)'/.exec(conditionText);
  if (!pathMatch) return null;
  const methodMatch = /\bmethod\s*===\s*'([^']*)'/.exec(conditionText);
  return { method: methodMatch?.[1] ?? '<any method>', path: pathMatch[1] || '(empty)' };
}

interface Match {
  line: number;
}

/**
 * Every block in `handle` (the top level, and each block an `if` opens),
 * checked on its own: two sibling `if`s naming the same literal method and
 * path/rest are a duplicate handler for that one request.
 */
function findDuplicateHandlers(source: string): string[] {
  const sourceFile = ts.createSourceFile(
    'harness.tsx',
    source,
    ts.ScriptTarget.Latest,
    true,
    ts.ScriptKind.TSX,
  );
  const handleFn = findHandleFunction(sourceFile);
  const lineOf = (node: ts.Node) =>
    sourceFile.getLineAndCharacterOfPosition(node.getStart(sourceFile)).line + 1;

  const problems: string[] = [];

  function checkBlock(block: ts.Block) {
    const groups = new Map<string, Match[]>();
    for (const stmt of block.statements) {
      if (!ts.isIfStatement(stmt)) continue;
      const route = routeLiteral(stmt.expression.getText(sourceFile));
      if (!route) continue;
      const signature = `${route.method} ${route.path}`;
      const list = groups.get(signature) ?? [];
      list.push({ line: lineOf(stmt) });
      groups.set(signature, list);
    }
    for (const [signature, list] of groups) {
      if (list.length > 1) {
        const lines = list.map((m) => `line ${m.line}`).join(' and ');
        problems.push(`${signature}: matched by more than one handler (${lines})`);
      }
    }
  }

  const walk = (node: ts.Node) => {
    if (ts.isBlock(node)) checkBlock(node);
    ts.forEachChild(node, walk);
  };
  walk(handleFn.body!);

  return problems;
}

describe('fakeApi dispatcher', () => {
  it('never lets two handlers match the same method and literal path', () => {
    const duplicates = findDuplicateHandlers(harnessSource);
    if (duplicates.length > 0) {
      throw new Error(
        `harness.tsx's dispatcher has a route matched by more than one handler; the ` +
          `earlier one always wins and the later one is dead code:\n` +
          duplicates.map((d) => `  - ${d}`).join('\n'),
      );
    }
  });

  it('is actually checking a meaningful number of routes (sanity check)', () => {
    // If this drops to (near) zero, the regex above stopped matching the
    // dispatcher's real shape — e.g. after a rename — and the test above
    // would be passing for the wrong reason.
    const sourceFile = ts.createSourceFile(
      'harness.tsx',
      harnessSource,
      ts.ScriptTarget.Latest,
      true,
      ts.ScriptKind.TSX,
    );
    const handleFn = findHandleFunction(sourceFile);
    let checked = 0;
    const walk = (node: ts.Node) => {
      if (ts.isIfStatement(node) && routeLiteral(node.expression.getText(sourceFile))) checked++;
      ts.forEachChild(node, walk);
    };
    walk(handleFn.body!);
    expect(checked).toBeGreaterThan(30);
  });
});
