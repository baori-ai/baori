export const set = (el: HTMLElement) => {
  el.style.transition = 'opacity var(--duration-fast)'
  el.style.setProperty('transition-duration', 'var(--duration-slow)')
  el.style.transform = 'none'
}
