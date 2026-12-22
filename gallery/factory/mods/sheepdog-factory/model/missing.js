// Sheepdog isn't installed on this computer (the tests first; the code follows).
export const SETUP_PROMPT = "", SETUP_AGENTS = [], SHEEPDOG_INSTALLER = { url: "https://example.invalid/install.sh", shell: "sh" };
export const INSTALLING_KEY = "sheepdog.installing";
export const sheepdogMissing = async () => false;
export const agentsBeforeInstall = () => ({ choice: null, install: [], next: null });
export const installArgv = ({ url, shell }) => ["sh", "-c", `curl -fsSL ${url} | ${shell}`];
export const trackInstalling = (record) => record;
