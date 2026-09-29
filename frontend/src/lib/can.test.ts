import { describe, expect, it } from 'vitest';
import { can, matchGlob } from './can';
import type { Rule } from './api';

/**
 * The document from the design's roles section, rule for rule. Everything the
 * evaluator promises is read off this one table, so a change to either side
 * shows up here.
 */
const document: Rule[] = [
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue'],
    conditions: {
      environment: { $in: ['dev', 'staging'] },
      secretPath: { $glob: '/jellyfin/**' },
    },
  },
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue', 'create', 'edit'],
    conditions: { environment: 'dev' },
  },
  {
    subject: 'secrets',
    inverted: true,
    action: ['readValue'],
    conditions: { secretName: { $glob: '*_ROOT_*' } },
  },
  { subject: 'secret-folders', action: ['read', 'create'] },
];

describe('globs', () => {
  const cases: [string, string, boolean][] = [
    // ** as a whole segment: the folder itself and everything below it.
    ['/jellyfin/**', '/jellyfin', true],
    ['/jellyfin/**', '/jellyfin/db', true],
    ['/jellyfin/**', '/jellyfin/db/replicas', true],
    ['/jellyfin/**', '/jellyfinx', false],
    ['/jellyfin/**', '/media', false],
    ['/**', '/', true],
    ['/**', '/anything/at/all', true],
    // * stays inside one segment.
    ['/jellyfin/*', '/jellyfin/db', true],
    ['/jellyfin/*', '/jellyfin/db/replicas', false],
    ['/jellyfin/*', '/jellyfin', false],
    ['/media/*/raw', '/media/films/raw', true],
    ['/media/*/raw', '/media/films/hd/raw', false],
    // A name is one segment, so * runs over the whole of it.
    ['*_ROOT_*', 'DB_ROOT_PASSWORD', true],
    ['*_ROOT_*', 'DB_ROOT_', true],
    ['*_ROOT_*', 'DB_PASSWORD', false],
    ['TZ', 'TZ', true],
    ['TZ', 'TZDATA', false],
    // Regular-expression punctuation is literal.
    ['/a.b/*', '/a.b/c', true],
    ['/a.b/*', '/axb/c', false],
  ];
  it.each(cases)('%s matches %s: %s', (pattern, value, expected) => {
    expect(matchGlob(pattern, value)).toBe(expected);
  });
});

describe('can', () => {
  const cases: [string, boolean, string, string, Parameters<typeof can>[3]?][] = [
    [
      'allows a read the first rule covers',
      true,
      'secrets',
      'readValue',
      { environment: 'staging', secretPath: '/jellyfin/db', secretName: 'PASSWORD' },
    ],
    [
      'allows the folder the glob names, not only what is under it',
      true,
      'secrets',
      'describeSecret',
      { environment: 'staging', secretPath: '/jellyfin', secretName: 'TZ' },
    ],
    [
      'refuses a path no rule covers',
      false,
      'secrets',
      'readValue',
      { environment: 'staging', secretPath: '/media', secretName: 'TZ' },
    ],
    [
      'refuses an environment outside the $in list',
      false,
      'secrets',
      'readValue',
      { environment: 'prod', secretPath: '/jellyfin/db', secretName: 'TZ' },
    ],
    [
      'allows anything in dev through the second rule',
      true,
      'secrets',
      'edit',
      { environment: 'dev', secretPath: '/media', secretName: 'TZ' },
    ],
    [
      'refuses an action no rule names',
      false,
      'secrets',
      'delete',
      { environment: 'dev', secretPath: '/media', secretName: 'TZ' },
    ],
    [
      'lets a forbid rule beat an allow that matches',
      false,
      'secrets',
      'readValue',
      { environment: 'dev', secretPath: '/media', secretName: 'DB_ROOT_PASSWORD' },
    ],
    [
      'forbids only the action it names',
      true,
      'secrets',
      'edit',
      { environment: 'dev', secretPath: '/media', secretName: 'DB_ROOT_PASSWORD' },
    ],
    ['allows a rule with no conditions anywhere', true, 'secret-folders', 'create'],
    ['refuses an action missing from an unconditional rule', false, 'secret-folders', 'delete'],
    ['ignores a subject nothing grants', false, 'role', 'read'],
  ];
  it.each(cases)('%s', (_name, expected, subject, action, resource) => {
    expect(can(document, subject, action, resource)).toBe(expected);
  });

  it('grants nothing with no rules', () => {
    expect(can([], 'secrets', 'describeSecret', { environment: 'dev' })).toBe(false);
  });

  it('does not care what order the rules are in', () => {
    const resource = { environment: 'dev', secretPath: '/media', secretName: 'DB_ROOT_PASSWORD' };
    expect(can([...document].reverse(), 'secrets', 'readValue', resource)).toBe(false);
  });

  it('leaves a rule out of a question that does not name its field', () => {
    // Asking about the environment alone: the forbid on a name is not about
    // that question, and the allow for dev still answers it.
    expect(can(document, 'secrets', 'readValue', { environment: 'dev' })).toBe(true);
    // An allow that turns on a field the caller did not give cannot be relied
    // on either, so a bare question about secrets in no environment is no.
    expect(can(document, 'secrets', 'readValue')).toBe(false);
  });

  it('keeps unknown subjects and actions, and grants nothing for them', () => {
    const imported: Rule[] = [
      { subject: 'certificates', action: ['read'] },
      { subject: 'secrets', action: ['rotate'] },
    ];
    expect(can(imported, 'certificates', 'read')).toBe(true);
    expect(can(imported, 'secrets', 'readValue')).toBe(false);
  });

  it('never widens on a condition it cannot read', () => {
    const unreadable = { $regex: '^A' } as unknown as Rule['conditions'];
    expect(
      can(
        [
          { subject: 'secrets', action: ['readValue'], conditions: { secretName: unreadable } },
        ] as Rule[],
        'secrets',
        'readValue',
        { secretName: 'A_KEY' },
      ),
    ).toBe(false);
    expect(
      can(
        [
          { subject: 'secrets', action: ['readValue'] },
          {
            subject: 'secrets',
            inverted: true,
            action: ['readValue'],
            conditions: { secretName: unreadable },
          } as Rule,
        ],
        'secrets',
        'readValue',
        { secretName: 'A_KEY' },
      ),
    ).toBe(false);
  });

  it('reads a bare string as $eq and honours $neq', () => {
    const rules: Rule[] = [
      { subject: 'secrets', action: 'describeSecret', conditions: { environment: 'prod' } },
      {
        subject: 'secrets',
        inverted: true,
        action: 'describeSecret',
        conditions: { secretName: { $neq: 'TZ' } },
      },
    ];
    expect(can(rules, 'secrets', 'describeSecret', { environment: 'prod', secretName: 'TZ' })).toBe(
      true,
    );
    expect(
      can(rules, 'secrets', 'describeSecret', { environment: 'prod', secretName: 'OTHER' }),
    ).toBe(false);
    expect(can(rules, 'secrets', 'describeSecret', { environment: 'dev', secretName: 'TZ' })).toBe(
      false,
    );
  });
});
