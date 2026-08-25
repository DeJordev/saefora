import vue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'
import vueParser from 'vue-eslint-parser'

const typeScriptFiles = ['**/*.{ts,tsx,mts,cts}']
const vueFiles = ['**/*.vue']

export default tseslint.config(
  {
    ignores: ['.nuxt/', '.output/', 'generated/'],
  },
  ...vue.configs['flat/recommended'],
  {
    files: vueFiles,
    languageOptions: {
      parser: vueParser,
      parserOptions: {
        parser: tseslint.parser,
      },
    },
  },
  ...tseslint.configs.recommended.map((config) => ({
    ...config,
    files: config.files ?? typeScriptFiles,
  })),
)
