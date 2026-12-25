// wrangler.toml bundles these as text.
declare module "*.svg" {
  const markup: string;
  export default markup;
}
// And this one as bytes.
declare module "*.png" {
  const bytes: ArrayBuffer;
  export default bytes;
}
