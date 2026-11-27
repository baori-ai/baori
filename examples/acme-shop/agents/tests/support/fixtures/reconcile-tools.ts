import { type Operation, Tool } from 'baori'

export class TakesAReference extends Tool {
  // @ts-expect-error reconcile is given an Operation, so a bare string parameter is refused
  reconcile(reference: string): string {
    return reference
  }
}

export class TakesNothing extends Tool {
  reconcile(): string {
    return 'asked'
  }
}

export class TakesAnOperation extends Tool {
  reconcile(op: Operation): string {
    return op.id
  }
}
