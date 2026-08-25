import vue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'

const typeScriptFiles = ['**/*.{ts,tsx,mts,cts}']

export default tseslint.config(
  {
    ignores: ['.nuxt/', '.output/', 'generated/'],
  },
  ...vue.configs['flat/recommended'],
  ...tseslint.configs.recommended.map((config) => ({
    ...config,
    files: config.files ?? typeScriptFiles,
  })),
)
