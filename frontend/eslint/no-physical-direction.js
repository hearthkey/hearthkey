/**
 * Refuses physical direction in class names.
 *
 * Tailwind ships a logical form of every horizontal utility, and a layout
 * written in start and end works in both reading directions with no second
 * stylesheet. This rule is what makes that a rule rather than a review
 * comment: it reads every string literal and template chunk under src/ and
 * reports the physical forms, plus the Sheet's old `side="left"`.
 *
 * Symmetric utilities (inset-x, mx, px, gap) are fine and are not matched.
 * Transforms have no logical form; they are paired with an `rtl:` variant by
 * hand, and `translate-x` is deliberately absent from the pattern below.
 */

/**
 * The physical utilities, as the design's table names them: the first group
 * always takes a value, the second is complete on its own (`text-left`,
 * `border-r`) or takes one (`border-l-2`).
 */
const PHYSICAL =
  /^-?(?:(ml|mr|pl|pr|left|right|inset-[lr])-|(text-left|text-right|border-[lr]|rounded-[lr])(?:-|$))/;

/** Variant prefixes (`md:`, `hover:`, `data-[side=left]:`) ahead of the utility. */
const VARIANTS = /^(?:[^:[\]]|\[[^\]]*\])*:/;

/**
 * Centring a fixed element is symmetric: `left-1/2` with `-translate-x-1/2`
 * puts a dialog in the middle of the viewport in either direction, and there
 * is no logical spelling of the transform half. The design keeps it.
 */
const SYMMETRIC = /^-?(left|right)-1\/2$/;

const LOGICAL = {
  ml: 'ms-*',
  mr: 'me-*',
  pl: 'ps-*',
  pr: 'pe-*',
  left: 'start-*',
  right: 'end-*',
  'text-left': 'text-start',
  'text-right': 'text-end',
  'border-l': 'border-s',
  'border-r': 'border-e',
  'rounded-l': 'rounded-s',
  'rounded-r': 'rounded-e',
  'inset-l': 'inset-s',
  'inset-r': 'inset-e',
};

/** The first physical class in `text`, or null. */
function physicalIn(text) {
  for (const word of String(text).split(/\s+/)) {
    const base = word.replace(VARIANTS, '');
    const match = PHYSICAL.exec(base);
    if (!match || SYMMETRIC.test(base)) continue;
    return { word, logical: LOGICAL[match[1] ?? match[2]] ?? 'its logical form' };
  }
  return null;
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description: 'Use Tailwind’s logical utilities so the layout follows the reading direction.',
    },
    schema: [],
    messages: {
      physical: 'Physical direction in "{{ word }}". Write {{ logical }} instead.',
      side: 'Sheet sides are "start" and "end", not "{{ value }}".',
    },
  },
  create(context) {
    function check(node, text) {
      const found = physicalIn(text);
      if (found) {
        context.report({ node, messageId: 'physical', data: found });
      }
    }
    return {
      Literal(node) {
        if (typeof node.value === 'string') check(node, node.value);
      },
      TemplateElement(node) {
        check(node, node.value.cooked ?? node.value.raw ?? '');
      },
      JSXAttribute(node) {
        if (node.name?.name !== 'side' || !node.value) return;
        const value =
          node.value.type === 'Literal'
            ? node.value.value
            : node.value.type === 'JSXExpressionContainer' &&
                node.value.expression.type === 'Literal'
              ? node.value.expression.value
              : null;
        if (value === 'left' || value === 'right') {
          context.report({ node, messageId: 'side', data: { value } });
        }
      },
    };
  },
};
