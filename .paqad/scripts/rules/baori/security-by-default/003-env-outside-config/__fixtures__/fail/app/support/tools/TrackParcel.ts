import { Tool } from 'baori'

/** Tracks a parcel with a key read straight from the environment. */
export class TrackParcel extends Tool {
  run(input: { id: string }) {
    return { id: input.id, token: process.env.CARRIER_TOKEN }
  }
}
