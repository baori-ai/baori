import { Tool } from 'baori'

/** Tracks a parcel through the carrier connection. */
export class TrackParcel extends Tool {
  static override readonly connection = 'carrier'

  run(input: { id: string }) {
    return this.connection<{ track(id: string): string }>('carrier').track(input.id)
  }
}
