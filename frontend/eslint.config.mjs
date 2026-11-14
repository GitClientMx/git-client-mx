import js from '@eslint/js';
import angular from 'angular-eslint';
import jsdoc from 'eslint-plugin-jsdoc';
import tseslint from 'typescript-eslint';
import blankLineAfterFunctionBrace from './eslint-rules/blank-line-after-function-brace.mjs';
import paramsOnOneLine from './eslint-rules/params-on-one-line.mjs';

export default tseslint.config(
  // bindings/ wordt door `wails3 generate bindings` geschreven; wat daar staat is niet van ons.
  { ignores: ['dist/**', 'out-tsc/**', '.angular/**', 'node_modules/**', 'bindings/**'] },

  {
    // Angular lint zijn templates met een eigen parser, dus elk blok is op bestandstype
    // afgebakend: de typebewuste regels hebben op een .html niets te zoeken en de parser
    // ervan begrijpt geen TypeScript.
    files: ['**/*.ts'],
    extends: [
      js.configs.recommended,
      ...tseslint.configs.recommendedTypeChecked,
      jsdoc.configs['flat/recommended-typescript-error'],
      ...angular.configs.tsRecommended,
    ],
    // Haalt de inline `template:` uit een @Component en biedt die aan als template.
    processor: angular.processInlineTemplates,
    languageOptions: {
      parserOptions: {
        // De root-tsconfig is een solution-config zonder eigen bestanden; de app en de specs
        // hebben elk een eigen tsconfig.
        project: ['./tsconfig.app.json', './tsconfig.spec.json', './tsconfig.e2e.json'],
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      // JSDoc op wat je exporteert, want dat is wat een ander bestand tegenkomt.
      // Als waarschuwing: alleen echte fouten breken de build.
      'jsdoc/require-jsdoc': ['warn', { publicOnly: true }],
      'jsdoc/require-param': 'off',
      'jsdoc/require-returns': 'off',
      'jsdoc/tag-lines': 'off',
      '@angular-eslint/directive-selector': ['error', { type: 'attribute', prefix: 'app', style: 'camelCase' }],
      '@angular-eslint/component-selector': ['error', { type: 'element', prefix: 'app', style: 'kebab-case' }],
    },
  },

  {
    // De config en de eigen regels. Ze staan in geen enkele tsconfig, dus typebewuste regels
    // kunnen er niet op draaien; ze krijgen alleen de kernregels.
    files: ['**/*.js', '**/*.mjs'],
    extends: [js.configs.recommended],
    languageOptions: {
      globals: { console: 'readonly', process: 'readonly' },
    },
  },

  {
    // De opmaak geldt voor alle code, of die nu in een tsconfig staat of niet.
    // Templates blijven erbuiten: dit zijn regels over JavaScript-syntaxis.
    files: ['**/*.ts', '**/*.js', '**/*.mjs'],
    plugins: {
      local: { rules: { 'blank-line-after-function-brace': blankLineAfterFunctionBrace, 'params-on-one-line': paramsOnOneLine } },
    },
    rules: {
      // De kernregel en niet @stylistic/max-len: die is pas in ESLint 11 weg, en
      // voor één regel is een extra plugin geen winst.
      'max-len': ['error', { code: 200 }],
      // Een lege regel vóór en na een control statement; als eerste of laatste
      // statement in een blok is er geen buur, dus daar hoeft niets. Een if met
      // else telt als één statement: de lege regel komt na de laatste `}`.
      'padding-line-between-statements': [
        'error',
        { blankLine: 'always', prev: '*', next: ['if', 'for', 'while', 'do', 'switch', 'try'] },
        { blankLine: 'always', prev: ['if', 'for', 'while', 'do', 'switch', 'try'], next: '*' },
      ],
      // Accolades ook bij één regel: een tweede regel eronder hoort er anders
      // ongemerkt niet bij.
      curly: ['error', 'all'],
      // Zonder deze regel zet de autofix van curly het blok op één regel:
      // `if (x) {doe();}`. Hiermee komt de body op een eigen regel.
      'brace-style': ['error', '1tbs'],
      // Parameters naast elkaar zolang de regel binnen 150 tekens blijft, anders één per
      // regel. Strakker dan max-len: een signatuur moet in één oogopslag te lezen zijn.
      'local/params-on-one-line': ['error', { maxLength: 150 }],
      // Een lege regel na de `{` van een functiedeclaratie of methode, niet van een arrow.
      'local/blank-line-after-function-brace': 'error',
    },
  },

  {
    // De tests beschrijven zichzelf via hun testnamen; JSDoc erbovenop is ruis.
    files: ['**/*.spec.ts', 'e2e/**/*.e2e.ts'],
    rules: { 'jsdoc/require-jsdoc': 'off' },
  },

  {
    // Angular-templates. Dit blok is de reden dat de andere blokken afgebakend zijn.
    files: ['**/*.html'],
    extends: [...angular.configs.templateRecommended, ...angular.configs.templateAccessibility],
  },
);
