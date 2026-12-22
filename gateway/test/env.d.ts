declare namespace Cloudflare {
  interface Env {
    COMPUTER: DurableObjectNamespace<import("../src/computer").Computer>;
  }
}
