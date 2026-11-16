# Where these fonts come from

Each family is one variable latin woff2 with its SIL Open Font License beside it. They were taken with `npm pack` from the packages below and copied by hand, with no install and no dependency added. To update a family, pack a newer version, copy the same two files, change the version and digest here.

| Family         | File                                     | License                  | Package                               | Version | SHA-256 of the woff2                                               |
| -------------- | ---------------------------------------- | ------------------------ | ------------------------------------- | ------- | ------------------------------------------------------------------ |
| Space Grotesk  | `space-grotesk-latin-wght-normal.woff2`  | `space-grotesk-OFL.txt`  | `@fontsource-variable/space-grotesk`  | 5.3.0   | `0640890476fc1198ab4de571fb658de443c4d85b66466ec09534a8737ab1ce9d` |
| Inter          | `inter-latin-wght-normal.woff2`          | `inter-OFL.txt`          | `@fontsource-variable/inter`          | 5.3.0   | `3100e775e8616cd2611beecfa23a4263d7037586789b43f035236a2e6fbd4c62` |
| JetBrains Mono | `jetbrains-mono-latin-wght-normal.woff2` | `jetbrains-mono-OFL.txt` | `@fontsource-variable/jetbrains-mono` | 5.3.0   | `18be452724bfdc236c074ca94a249a7f41a86752c7d04ab258ce9ed5651f6a7e` |

The weights in use are Space Grotesk 500 and 700, Inter 400, 500 and 600, and JetBrains Mono 400 and 500. These files are static assets, outside the 300KB gzipped limit on built JS and CSS.
