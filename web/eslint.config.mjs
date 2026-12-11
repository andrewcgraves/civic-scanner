import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import prettier from "eslint-config-prettier/flat";
import tseslint from "typescript-eslint";

const ENV_MESSAGE =
  "Read the environment in next.config.ts or a src/lib/**/config.ts module.";

const PROCESS_IMPORTS = ["process", "node:process"].map((name) => ({
  name,
  importNames: ["default", "env"],
  message: ENV_MESSAGE,
}));

const PAGE_LINK_RULES = [
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > Literal[value=/^\\/(?!auth\\/)/]",
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > JSXExpressionContainer > Literal[value=/^\\/(?!auth\\/)/]",
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > JSXExpressionContainer > TemplateLiteral > TemplateElement:first-child[value.raw=/^\\/(?!auth\\/)/]",
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > JSXExpressionContainer > Identifier[name=/_PATH$/]:not([name=/SIGN_IN_PATH$/])",
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > JSXExpressionContainer > MemberExpression[object.name='routes']",
  "JSXOpeningElement[name.name='a'] > JSXAttribute[name.name='href'] > JSXExpressionContainer > CallExpression > MemberExpression.callee[object.name='routes']:not([property.name=/^(signIn|agencyFeed)$/])",
].map((selector) => ({
  selector,
  message: "Link to pages with next/link.",
}));

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    files: ["**/*.ts", "**/*.tsx"],
    extends: [
      tseslint.configs.strictTypeChecked,
      tseslint.configs.stylisticTypeChecked,
    ],
    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      "@typescript-eslint/consistent-type-imports": "error",
      "@typescript-eslint/restrict-template-expressions": [
        "error",
        {
          allowAny: false,
          allowBoolean: false,
          allowNever: false,
          allowNullish: false,
          allowRegExp: false,
          allowNumber: true,
        },
      ],
      "@typescript-eslint/switch-exhaustiveness-check": [
        "error",
        {
          allowDefaultCaseForExhaustiveSwitch: false,
          considerDefaultExhaustiveForUnions: false,
        },
      ],
    },
  },
  {
    files: ["**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs}"],
    rules: {
      "no-restricted-properties": [
        "error",
        { object: "process", property: "env", message: ENV_MESSAGE },
        { object: "globalThis", property: "process", message: ENV_MESSAGE },
      ],
      "no-restricted-imports": ["error", { paths: PROCESS_IMPORTS }],
    },
  },
  {
    files: ["next.config.ts", "src/lib/**/config.ts"],
    rules: {
      "no-restricted-properties": "off",
    },
  },
  {
    files: ["**/*.tsx"],
    rules: {
      "no-restricted-syntax": ["error", ...PAGE_LINK_RULES],
    },
  },
  {
    files: ["src/components/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: PROCESS_IMPORTS,
          patterns: [
            {
              regex: "^(@/|(\\.\\./)+)app(/|$)",
              message: "Components must not import from app.",
            },
          ],
        },
      ],
    },
  },
  {
    files: ["src/lib/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: PROCESS_IMPORTS,
          patterns: [
            {
              regex: "^(@/|(\\.\\./)+)(app|components)(/|$)",
              message: "lib must not import from app or components.",
            },
          ],
        },
      ],
    },
  },
  {
    files: ["src/**/*.{ts,tsx}"],
    ignores: ["src/**/*.test.{ts,tsx}", "src/test-support/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["@/test-support/*"],
              message: "Test support is for tests only.",
            },
          ],
        },
      ],
    },
  },
  {
    files: ["src/**/*.tsx"],
    ignores: ["src/components/ui/**"],
    rules: {
      "no-restricted-syntax": [
        "error",
        ...PAGE_LINK_RULES,
        {
          selector: "JSXOpeningElement[name.name='button']",
          message: "Use Button from @/components/ui/button.",
        },
        {
          selector:
            "JSXOpeningElement[name.name='input']:not(:has(JSXAttribute[name.name='type'][value.value=/^(file|hidden|radio|checkbox)$/])):not(:has(JSXAttribute[name.name='type'][value.expression.value=/^(file|hidden|radio|checkbox)$/]))",
          message: "Use Input from @/components/ui/input.",
        },
      ],
    },
  },
  prettier,
  globalIgnores([
    ".next/**",
    "out/**",
    "build/**",
    "coverage/**",
    "reports/**",
    ".stryker-tmp/**",
    "next-env.d.ts",
    "src/lib/api/v1.d.ts",
  ]),
]);
