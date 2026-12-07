import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";
import vue from "eslint-plugin-vue";
import vueParser from "vue-eslint-parser";

export default tseslint.config(
  { ignores: ["dist/**", "node_modules/**", "src/vite-env.d.ts", "bindings/**"] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...vue.configs["flat/recommended"],
  {
    files: ["**/*.vue"],
    languageOptions: {
      parser: vueParser,
      parserOptions: {
        parser: tseslint.parser,
        ecmaVersion: "latest",
        sourceType: "module",
        extraFileExtensions: [".vue"],
      },
    },
    rules: {
      // 原型阶段允许用 v-html 渲染自有的图标与品牌标记
      "vue/no-v-html": "off",
      // 单字组件名（AppIcon 等）与多词规则冲突，关掉
      "vue/multi-word-component-names": "off",
      // 纯排版风格规则关掉：代码风格已经统一，不需要 lint 管换行
      "vue/singleline-html-element-content-newline": "off",
      "vue/multiline-html-element-content-newline": "off",
      "vue/max-attributes-per-line": "off",
      "vue/html-self-closing": "off",
      "vue/first-attribute-linebreak": "off",
      "vue/html-closing-bracket-newline": "off",
      "vue/html-indent": "off",
      "vue/attributes-order": "off",
      "vue/html-quotes": "off",
      // 表单里的按钮默认是 submit，漏写 type 会触发意外提交
      "vue/html-button-has-type": "error",
    },
  },
  {
    languageOptions: {
      globals: { ...globals.browser, ...globals.node },
    },
    rules: {
      "@typescript-eslint/no-explicit-any": "warn",
      "@typescript-eslint/no-unused-vars": ["warn", { argsIgnorePattern: "^_", varsIgnorePattern: "^_" }],
      "no-console": ["warn", { allow: ["warn", "error"] }],
    },
  },
  {
    // 测试里常在一个文件中挂载多个临时组件，这条规则不适用
    files: ["tests/**/*.ts", "tests/**/*.spec.ts"],
    rules: {
      "vue/one-component-per-file": "off",
    },
  },
);
