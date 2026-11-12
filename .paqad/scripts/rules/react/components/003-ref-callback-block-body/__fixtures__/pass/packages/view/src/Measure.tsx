export const Measure = ({ onSize }: { onSize: (width: number) => void }) => (
  <div
    ref={(node) => {
      if (node !== null) onSize(node.clientWidth)
    }}
  >
    measured
  </div>
)
