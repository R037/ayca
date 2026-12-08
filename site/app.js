document.querySelectorAll('.copy').forEach(function (button) {
  button.addEventListener('click', function () {
    const text = button.getAttribute('data-copy');

    function showCopied() {
      button.textContent = 'copied';
      button.classList.add('done');
      setTimeout(function () {
        button.textContent = 'copy';
        button.classList.remove('done');
      }, 1500);
    }

    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(showCopied, function () {});
    } else if (!navigator.clipboard) {
      const textarea = document.createElement('textarea');
      const focused = document.activeElement;
      textarea.value = text;
      textarea.readOnly = true;
      textarea.style.position = 'fixed';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);
      textarea.select();
      try {
        if (document.execCommand('copy')) showCopied();
      } catch {
        // Leave the button unchanged when copying is unavailable.
      } finally {
        textarea.remove();
        focused?.focus();
      }
    }
  });
});

(function () {
  const nav = navigator;
  const platform = (nav.userAgentData && nav.userAgentData.platform) || nav.platform || '';
  const ua = nav.userAgent || '';
  const hint = platform + ' ' + ua;
  let os = '';
  // Check mobile first: Android and iOS user agents also mention Linux or Mac.
  if (/android|iphone|ipad|ipod/i.test(hint)) os = '';
  else if (/^win/i.test(platform) || (!platform && /windows/i.test(ua))) os = 'windows';
  else if (/mac/i.test(platform) || (!platform && /macintosh/i.test(ua))) os = 'mac';
  else if (/linux|x11|cros/i.test(hint)) os = 'linux';
  if (os === 'windows') {
    const note = document.getElementById('win-note');
    if (note) note.hidden = false;
    return;
  }
  if (!os) return;
  const card = document.querySelector('.dl .card[data-os="' + os + '"]');
  if (card) card.classList.add('is-yours');
})();
