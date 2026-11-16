# Git

- Commit one coherent change at a time, with a message that explains why, not just what. <!-- @rule RL-c1df -->
- Do not rewrite or force-push published history without explicit instruction. <!-- @rule RL-6fcb -->
- Keep build artifacts, dependencies, and secrets out of commits via `.gitignore`. <!-- @rule RL-ea76 -->
- The root .gitignore ignores *.local (so .env.local and .env.*.local files cannot be committed), not only .env. <!-- @rule RL-e9be discovered:rd-20261116-025342 -->
