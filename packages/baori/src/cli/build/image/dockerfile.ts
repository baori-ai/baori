/** The runtime image a built agent image sits on, and the one port it serves. */
export interface DockerfileChoice {
  readonly runtimeImage: string
  readonly port: number
}

/** The default runtime image a built agent image is FROM when none is named. */
export const defaultRuntimeImage = 'baori-runtime:latest'

/** The default port the agent image serves the guard on. */
export const defaultImagePort = 4317

const lines = (choice: DockerfileChoice): readonly string[] => [
  `FROM ${choice.runtimeImage}`,
  'COPY .baori/plans /var/task/plans',
  'COPY .baori/entries.json /var/task/entries.json',
  'COPY .baori/tools.json /var/task/tools.json',
  'USER 2000:2000',
  `EXPOSE ${String(choice.port)}`,
  'CMD [ "bootstrap" ]',
]

/**
 * The small, hardened agent Dockerfile: FROM the runtime image, the compiled plans, entries and
 * tools copied in, a non-root user, one exposed port, and no build-time network step (no RUN). The
 * agent's own project code is added once the full worker is wired into the image.
 */
export function agentDockerfile(choice: DockerfileChoice): string {
  return `${lines(choice).join('\n')}\n`
}
