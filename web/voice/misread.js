// "Sheepdog read this wrong": the screen as Sheepdog read it, for the person to
// read and paste into an issue. Nothing is sent: the page has a Copy button and
// a link to GitHub that carries nothing. iOS has the same words (MisreadSheet.swift).

export const SAYS = {
  button: 'Sheepdog read this wrong',
  unread: "Sheepdog can't read this screen. Look at its terminal.",
  title: 'Report a misread screen',
  what: 'This is the screen as Sheepdog read it, and what it made of it. Sheepdog hides what looks like keys, passwords and addresses, but can miss some.',
  check: 'Read every line before you paste it: an issue is public. Names, code, paths and passwords without a label can still be in it. Sheepdog sends it nowhere.',
  loading: 'Reading the screen…',
  failed: 'The screen could not be read.',
  again: 'Try again',
  copy: 'Copy',
  copied: 'Copied',
  byHand: 'Could not copy. The text is selected: copy it by hand.',
  issue: 'Open a new issue',
};

/** What an agent at an unread screen needs: its last_block says whether that asks something. */
export const unreadSays = (block) => (block.question ? `Answer in its terminal: ${block.question}` : SAYS.unread);

/** read: the answer of a GET as an object, or null. */
export function createMisread({ $, read }) {
  let pane = '';
  let turn = 0; // a late answer of an earlier screen is dropped

  function show(text, trouble) {
    $('misread-text').textContent = text;
    $('misread-text').hidden = $('misread-acts').hidden = !text;
    $('misread-news').textContent = trouble;
    $('misread-news').hidden = !trouble;
    $('misread-copy').textContent = SAYS.copy;
    $('misread-again').hidden = trouble !== SAYS.failed;
  }

  async function load() {
    const mine = ++turn;
    show('', SAYS.loading);
    const got = await read('/api/agents/' + encodeURIComponent(pane) + '/misread').catch(() => null);
    if (mine === turn) show(got?.text || '', got?.text ? '' : SAYS.failed);
  }

  $('misread-again').addEventListener('click', load);
  $('misread-copy').addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText($('misread-text').textContent);
      $('misread-copy').textContent = SAYS.copied;
    } catch (_) { // not on this address, or the browser said no
      getSelection().selectAllChildren($('misread-text'));
      $('misread-news').textContent = SAYS.byHand;
      $('misread-news').hidden = false;
    }
  });
  $('misread-dialog').addEventListener('close', () => { turn++; show('', ''); });

  return {
    open(id) {
      pane = id;
      $('misread-dialog').showModal();
      return load();
    },
  };
}
