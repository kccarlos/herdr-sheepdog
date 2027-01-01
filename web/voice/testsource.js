// What only the test page (/voice?dev=1) has: a file in place of the microphone,
// and its transcript. The sound itself stays in app.js.

// wireTestSource is the test page's file in place of the microphone.
export function wireTestSource({ $, state, startSource, render, showError, loadFileBytes, loadBundledFixture, playFile, ensureAudio, fixture }) {
  $('source').addEventListener('change', async (e) => {
    state.source = e.target.value;
    if (!state.userDisconnected) {
      try { await startSource(); } catch (err) { showError(`audio: ${err.message || err}`); }
    }
    render();
  });
  $('file-input').addEventListener('change', async (e) => {
    const f = e.target.files && e.target.files[0];
    if (!f) return;
    try {
      await loadFileBytes(await f.arrayBuffer(), f.name);
      if (!state.userDisconnected) playFile();
    } catch (err) {
      showError(`decode ${f.name}: ${err.message || err}`);
    }
  });
  $('file-bundled').addEventListener('click', async () => {
    try {
      if (await loadBundledFixture(false) && !state.userDisconnected) playFile();
    } catch (err) {
      showError(`fetch ${fixture}: ${err.message || err}`);
    }
  });
  $('file-play').addEventListener('click', async () => {
    try {
      await ensureAudio();
      playFile();
    } catch (err) {
      showError(`audio: ${err.message || err}`);
    }
  });
  $('file-loop').addEventListener('change', (e) => {
    if (state.fileSource) state.fileSource.loop = e.target.checked;
  });
}

/** The lines of the test page; the app has the conversation (screens.js). */
export function renderTranscript({ $, state, openCard }) {
  const box = $('transcript');
  const key = JSON.stringify(state.transcript);
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  box.textContent = '';
  if (state.transcript.length === 0) {
    const p = document.createElement('p');
    p.className = 'muted';
    p.textContent = 'Nothing yet.';
    box.appendChild(p);
    return;
  }
  for (const t of state.transcript) {
    if (t.card) {
      const line = document.createElement('div');
      line.className = 'line card-row';
      const dir = document.createElement('span');
      dir.className = 'dir';
      dir.textContent = 'card';
      const open = document.createElement('button');
      open.className = 'card-open';
      open.textContent = t.text;
      open.setAttribute('aria-label', `Open card: ${t.text}`);
      open.addEventListener('click', () => openCard(t.card));
      line.append(dir, open);
      box.appendChild(line);
      continue;
    }
    const line = document.createElement('div');
    line.className = `line ${t.dir}${t.final ? '' : ' partial'}`;
    const dir = document.createElement('span');
    dir.className = 'dir';
    dir.textContent = t.dir === 'in' ? 'you' : 'voice';
    const text = document.createElement('span');
    text.className = 'text';
    text.textContent = t.text + (t.final ? '' : ' …');
    line.append(dir, text);
    box.appendChild(line);
  }
  box.scrollTop = box.scrollHeight;
}
