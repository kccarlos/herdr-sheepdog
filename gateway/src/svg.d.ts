// wrangler.toml bundles these as text.
declare module "*.svg" {
  const markup: string;
  export default markup;
}
