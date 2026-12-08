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
