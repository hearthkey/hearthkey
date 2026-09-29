import { describe, expect, it } from 'vitest';
import type { Rule } from './api';
import {
  actionsOf,
  grantsPrivileges,
  isKnownSubject,
  parseDocument,
  readText,
  readValues,
  subjectSpec,
  withAction,
  withCondition,
  withInverted,
  withSubject,
  writeText,
  writeValues,
} from './permissions';

describe('the subject table', () => {
  it('knows the subjects D09 names and nothing else', () => {
    expect(isKnownSubject('secrets')).toBe(true);
    expect(isKnownSubject('audit-logs')).toBe(true);
    expect(isKnownSubject('certificates')).toBe(false);
  });

  it('gives each subject its own actions and conditions', () => {
    expect(subjectSpec('secrets')?.actions).toEqual([
      'describeSecret',
      'readValue',
      'create',
      'edit',
      'delete',
    ]);
    expect(subjectSpec('member')?.actions).toContain('grant-privileges');
    expect(subjectSpec('member')?.conditions).toEqual([]);
    // A folder is the project's, in no environment, so only its path narrows it.
    expect(subjectSpec('secret-folders')?.conditions).toEqual(['secretPath']);
  });
});

describe('reading a rule', () => {
  it('takes one action or a list', () => {
    expect(actionsOf({ subject: 'role', action: 'read' })).toEqual(['read']);
    expect(actionsOf({ subject: 'role', action: ['read', 'edit'] })).toEqual(['read', 'edit']);
  });

  it('counts grant-privileges only where it is allowed, not forbidden', () => {
    const rule: Rule = { subject: 'member', action: ['read', 'grant-privileges'] };
    expect(grantsPrivileges(rule)).toBe(true);
    expect(grantsPrivileges({ ...rule, inverted: true })).toBe(false);
    expect(grantsPrivileges({ subject: 'member', action: ['read'] })).toBe(false);
  });
});

describe('reading a condition', () => {
  it('reads a bare string, $eq and $in as a set of values', () => {
    expect(readValues('dev')).toEqual({ kind: 'values', values: ['dev'] });
    expect(readValues({ $eq: 'dev' })).toEqual({ kind: 'values', values: ['dev'] });
    expect(readValues({ $in: ['dev', 'staging'] })).toEqual({
      kind: 'values',
      values: ['dev', 'staging'],
    });
    expect(readValues(undefined)).toEqual({ kind: 'values', values: [] });
  });

  it('reads a bare string and $glob as one pattern', () => {
    expect(readText('/jellyfin')).toEqual({ kind: 'text', text: '/jellyfin', isGlob: false });
    expect(readText({ $glob: '/jellyfin/**' })).toEqual({
      kind: 'text',
      text: '/jellyfin/**',
      isGlob: true,
    });
  });

  it('refuses to guess at a shape the cards cannot show', () => {
    expect(readValues({ $neq: 'prod' })).toEqual({ kind: 'unsupported' });
    expect(readValues({ $glob: 'pro*' })).toEqual({ kind: 'unsupported' });
    expect(readText({ $in: ['/a', '/b'] })).toEqual({ kind: 'unsupported' });
    expect(readText({ $eq: '/a', $glob: '/b' })).toEqual({ kind: 'unsupported' });
  });
});

describe('writing a condition', () => {
  it('writes one value bare and several with $in, as D09 does', () => {
    expect(writeValues([])).toBeUndefined();
    expect(writeValues(['dev'])).toBe('dev');
    expect(writeValues(['dev', 'staging'])).toEqual({ $in: ['dev', 'staging'] });
  });

  it('makes a pattern a glob exactly when it has a star in it', () => {
    expect(writeText('')).toBeUndefined();
    expect(writeText('/jellyfin')).toBe('/jellyfin');
    expect(writeText('/jellyfin/**')).toEqual({ $glob: '/jellyfin/**' });
  });

  it('drops the conditions object once the last one is cleared', () => {
    const rule: Rule = {
      subject: 'secrets',
      action: ['readValue'],
      conditions: { environment: 'dev' },
    };
    expect(withCondition(rule, 'environment', undefined)).toEqual({
      subject: 'secrets',
      action: ['readValue'],
    });
    expect(Object.keys(withCondition(rule, 'environment', undefined))).not.toContain('conditions');
  });
});

describe('changing a rule', () => {
  it('keeps the subject’s own action order however they are ticked', () => {
    let rule: Rule = { subject: 'secrets', action: [] };
    rule = withAction(rule, 'delete', true);
    rule = withAction(rule, 'describeSecret', true);
    expect(rule.action).toEqual(['describeSecret', 'delete']);
    expect(withAction(rule, 'delete', false).action).toEqual(['describeSecret']);
  });

  it('keeps an action the subject does not list, after the ones it does', () => {
    const rule: Rule = { subject: 'secrets', action: ['rotate'] };
    expect(withAction(rule, 'readValue', true).action).toEqual(['readValue', 'rotate']);
  });

  it('drops what the new subject cannot say when the subject changes', () => {
    const rule: Rule = {
      subject: 'secrets',
      action: ['readValue', 'create'],
      conditions: { environment: 'dev', secretPath: '/jellyfin', secretName: 'TZ' },
    };
    expect(withSubject(rule, 'member')).toEqual({ subject: 'member', action: ['create'] });
    expect(withSubject(rule, 'secret-folders')).toEqual({
      subject: 'secret-folders',
      action: ['create'],
      conditions: { secretPath: '/jellyfin' },
    });
  });

  it('leaves inverted out entirely rather than writing false', () => {
    const rule: Rule = { subject: 'role', action: ['read'], inverted: true };
    expect(withInverted(rule, false)).toEqual({ subject: 'role', action: ['read'] });
    expect('inverted' in withInverted(rule, false)).toBe(false);
    expect(withInverted({ subject: 'role', action: ['read'] }, true).inverted).toBe(true);
  });
});

describe('parsing the JSON tab', () => {
  it('accepts a list of rules', () => {
    expect(parseDocument('[{"subject":"role","action":["read"]}]')).toEqual({
      ok: true,
      rules: [{ subject: 'role', action: ['read'] }],
    });
  });

  it('says which way it is wrong', () => {
    expect(parseDocument('[')).toEqual({ ok: false, reason: 'malformed' });
    expect(parseDocument('{"subject":"role"}')).toEqual({ ok: false, reason: 'not_a_list' });
    expect(parseDocument('["role"]')).toEqual({ ok: false, reason: 'not_a_list' });
  });

  it('keeps an unknown rule exactly as it was written', () => {
    const text = '[{"subject":"certificates","action":["read"],"note":"from an import"}]';
    const parsed = parseDocument(text);
    expect(parsed.ok).toBe(true);
    if (parsed.ok) expect(JSON.stringify(parsed.rules)).toBe(text);
  });
});
