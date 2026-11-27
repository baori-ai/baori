// The end of a confirmation window. A window a script opened closes itself once the answer is confirmed. A browser
// keeps a window a person opened, so there the done sentence stays and takes the focus, for a screen reader to read.
const done = document.querySelector('[data-done]')
if (done) {
  window.close()
  if (!window.closed) {
    done.tabIndex = -1
    done.focus()
  }
}
