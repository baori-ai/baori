export const Watch = ({ watch }: { watch: (node: Element) => () => void }) => (
  <section
    ref={(node: HTMLElement | null): (() => void) | undefined => {
      if (node === null) return undefined
      return watch(node)
    }}
  />
)
