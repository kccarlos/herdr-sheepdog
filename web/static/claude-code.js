// Ask from Claude Code on the computer Sheepdog runs on (docs/commands.md): the whole page, for any
// page. The page gives it an element, its style and, if it must sign in again, its fetch.
const $ = (id) => document.getElementById(id);
const DOCS = 'https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/commands.md#ask-from-claude-code';
const REMOVE = 'claude mcp remove --scope user sheepdog';
const box = (id, tag, text = '') => `<div class="copy"><${tag} id="cc-${id}">${text}</${tag}><button id="cc-copy-${id}" aria-describedby="cc-${id}">Copy</button></div><p id="cc-said-${id}" class="small muted" aria-live="polite"></p>`;
const PAGE = `
<ol>
  <li>Run this once in a terminal on <b id="cc-computer"></b>:${box('add', 'code')}<p class="small muted">Already added with another port? Take it out first, below.</p></li>
  <li>Ask in Claude Code:${box('ask', 'span', 'What are my agents doing?')}</li>
</ol>
<h4>Hand over a plan</h4>
<p>Plan the work with Claude Code, then say:</p>${box('plan', 'span', 'Send this plan to Sheepdog')}
<p class="small muted">It waits in the iPhone or iPad app. Nothing runs until you press Start.</p>
<h4>What it gets</h4>
<p>The names of this computer, your folders, agents and factory projects, their state and since when, and what kind of thing waits for you. After you start a plan, also each task’s title, step and pull request link. Never your screens, commands or questions. With these tools it cannot start, approve or answer anything. What it gets goes to Claude Code’s AI provider. <a href="${DOCS}" target="_blank" rel="noopener">All of it</a></p>
<h4>Take it out again</h4>
${box('remove', 'code', REMOVE)}
<p class="small muted">Other programs on <span id="cc-other"></span> that speak MCP over HTTP can use the same address.</p>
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
