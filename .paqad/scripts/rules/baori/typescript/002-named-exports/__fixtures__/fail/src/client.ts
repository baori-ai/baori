export interface Client {
  baseUrl: string
}

export default function createClient(baseUrl: string): Client {
  return { baseUrl }
}
