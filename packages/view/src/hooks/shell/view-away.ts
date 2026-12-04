/** Whether the Living view is hidden behind another page, so its keys are left to the page in front. */
export const viewAway = (): boolean => {
  const app = document.querySelector('[data-app="yes"]')
  return app !== null && app.closest('[hidden]') !== null
}
