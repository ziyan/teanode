export default {
  extends: ['stylelint-config-standard'],
  rules: {
    // Existing cascade order is intentional; 644 selectors would need review before this rule can be enabled.
    'no-descending-specificity': null,
    // Prettier owns blank-line formatting, and the stylesheet groups related selectors without mandatory gaps.
    'rule-empty-line-before': null,
    // Prettier owns blank-line formatting around explanatory comments.
    'comment-empty-line-before': null,
    // Prettier owns blank-line formatting around media queries.
    'at-rule-empty-line-before': null,
    // Prettier owns blank-line formatting within declaration blocks.
    'declaration-empty-line-before': null,
    // Prettier owns blank-line formatting between token groups.
    'custom-property-empty-line-before': null,
    // Safari-specific declarations remain so existing controls and text keep their layout.
    'property-no-vendor-prefix': null,
    // A color outside the palette must use a token.
    'color-no-hex': true,
    // Color names conceal which token a component uses.
    'color-named': 'never',
    // Color functions belong in the palette, where both themes define their values.
    'function-disallowed-list': ['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color'],
    // An important declaration bypasses the local cascade.
    'declaration-no-important': true,
    // Component styles use classes, so an element id never controls its appearance.
    'selector-max-id': 0,
    // Values that already have a token use that token; numeric z-index values use a named layer.
    'declaration-property-value-disallowed-list': {
      // Type roles define these sizes.
      'font-size': [/\b(?:12(?:\.5)?|14|15)px\b/],
      // The radius scale defines these corners.
      'border-radius': [/\b(?:6|8|12|999)px\b/],
      // The spacing scale defines these gaps.
      gap: [/\b(?:6|8|12|16|20|24)px\b/],
      // The spacing scale defines these insets.
      padding: [/\b(?:6|8|12|16|20|24)px\b/],
      // The spacing scale defines these margins.
      margin: [/\b(?:6|8|12|16|20|24)px\b/],
      // A layer needs a name at the declaration site.
      'z-index': [/^-?\d+$/],
    },
  },
  overrides: [
    {
      // Token definitions are the source of literal colors.
      files: ['src/tokens.css'],
      rules: {
        // The palette defines the colors that other styles reference.
        'color-no-hex': null,
        'color-named': null,
        'function-disallowed-list': null,
      },
    },
  ],
}
