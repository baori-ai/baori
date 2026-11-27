// Moves the keyboard focus to a refusal sentence, so a screen reader reads it first.
const alert = document.querySelector('[role="alert"]')
if (alert) {
  alert.tabIndex = -1
  alert.focus()
}
