const generation = Number(document.currentScript.dataset.generation);
const alert = document.getElementById('mf-output-preview-error');
const message = alert.querySelector('p');

async function poll() {
  try {
    const result = await fetch('status', {
      cache: 'no-store',
      signal: AbortSignal.timeout(5000),
    });
    if (!result.ok) throw new Error('Preview status unavailable');
    const status = await result.json();
    if (status.generation > generation) {
      window.location.reload();
      return;
    }

    const diagnostic = status.state === 'failed' ? status.diagnostic : '';
    if (message.textContent !== (diagnostic || '')) {
      message.textContent = diagnostic || '';
    }
    alert.hidden = !diagnostic;
  } catch {
    // Keep the displayed page and any reported build failure while retrying.
  }
  window.setTimeout(poll, 500);
}

poll();
