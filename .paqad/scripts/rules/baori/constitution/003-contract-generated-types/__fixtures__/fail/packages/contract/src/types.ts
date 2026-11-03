// Types for the widget schema, kept up to date by hand.

export interface Widget {
  name: string
  size?: number
}

export type Gadget = Widget & { owner: string }
