// Ask from Claude Code on the computer Sheepdog runs on (docs/commands.md): the whole page, for any
// page. The page gives it an element, its style and, if it must sign in again, its fetch.
const $ = (id) => document.getElementById(id);
const DOCS = 'https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/commands.md#ask-from-claude-code';
const REMOVE = 'claude mcp remove --scope user sheepdog';
const box = (id, tag, text = '') => `<div class="copy"><${tag} id="cc-${id}">${text}</${tag}><button id="cc-copy-${id}" aria-describedby="cc-${id}">Copy</button></div><p id="cc-said-${id}" class="small muted" aria-live="polite"></p>`;
const PAGE = `
<details id="cc-box"><summary><b>Claude Code on <span id="cc-computer"></span></b></summary>
<ol class="guide">
  <li>Run this once in a terminal there:${box('add', 'code')}</li>
  <li>Ask in Claude Code:${box('ask', 'span', 'How are my herdr agents doing?')}</li>
  <li>To hand over a plan, make it there, then say:${box('plan', 'span', 'Send this plan to Sheepdog')}<p class="small muted">It waits in the web app, and in the iPhone and iPad app. Nothing runs until you press Start.</p></li>
</ol>
<dl class="gives">
  <div><dt>Gets</dt><dd>The names of this computer, your folders, agents and factory projects, their state and since when, and what kind of thing waits for you. After you start a plan, also each task’s title, step and pull request link.</dd></div>
  <div><dt>Never</dt><dd>Your screens, commands or questions.</dd></div>
  <div><dt>Cannot</dt><dd>With these tools, start, approve or answer anything.</dd></div>
  <div><dt>Goes to</dt><dd>Claude Code’s AI provider. <a href="${DOCS}" target="_blank" rel="noopener">All of it</a></dd></div>
</dl>
<details><summary>Take it out again, or change the port</summary>${box('remove', 'code', REMOVE)}
<p class="small muted">Added with another port? Take it out, then add it again. Other programs on <span id="cc-other"></span> that speak MCP over HTTP can use the same address.</p></details>
</details>
`;

// mountClaudeCode puts the page into el. load asks for the address, and says whether there is one.
export function mountClaudeCode(el, { fetch = globalThis.fetch } = {}) {
  const get = (path) => fetch(path, { cache: 'no-store' }).then((r) => r.json()).catch(() => ({}));
  el.innerHTML = PAGE;
  const ids = ['add', 'ask', 'plan', 'remove'];
  for (const id of ids) {
    $('cc-copy-' + id).addEventListener('click', async () => {
      let said = 'Copied';
      try { await navigator.clipboard.writeText($('cc-' + id).textContent); } catch (_) { said = 'Could not copy'; }
      for (const x of ids) $('cc-said-' + x).textContent = x === id ? said + '.' : '';
    });
  }
  return {
    async load() {
      const [state, hello] = await Promise.all([get('/api/state'), get('/api/hello')]);
      if (!state.mcp_url) return false;
      $('cc-add').textContent = 'claude mcp add --scope user --transport http sheepdog ' + state.mcp_url;
      $('cc-computer').textContent = $('cc-other').textContent = (hello.computer && hello.computer.name) || 'the computer Sheepdog runs on';
      return true;
    },
  };
}
