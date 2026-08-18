/** @type {import('@hey-api/openapi-ts').UserConfig} */
export default {
  input: '../openapi.yaml',
  output: '../../web/generated',
  plugins: ['@hey-api/client-fetch'],
};
