# Code shape

How a source file looks, in TypeScript and Go. Numbers are deliberately tight: an AI follows a number better than an adjective, and a small file is one a person reads in one go. Test files (`*.test.ts`, `*_test.go`), fixtures, generated files and JSON are exempt unless a rule says otherwise.

<!-- trigger: packages/**, runtime/**, examples/** -->

- No comments inside code. A comment is allowed only as a doc comment directly above a declaration (`/** ... */` in TypeScript; `//` lines in Go above a declaration or the `package` clause), as a tool directive (a shebang, `//go:build`, `//go:generate`, `// @ts-expect-error <reason>`, `// eslint-disable-next-line <rule> -- <reason>`) or as the generated-file header. MUST NOT write a comment inside a function or method body, at the end of a line of code, or as commented-out code; the reason behind code goes in the module doc under `docs/modules/`. <!-- @rule RL-7b98 -->
- A TypeScript source file has at most 150 lines of code, blank lines and comments excluded; a Go source file at most 300; a test file at most 300. <!-- @rule RL-8fa9 -->
- A function or method has at most 40 lines, a cyclomatic complexity of at most 10 and a nesting depth of at most 3. In Go, at most 30 statements and a cognitive complexity of at most 15. <!-- @rule RL-786d -->
- A function takes at most 3 parameters; more go in one options object (TypeScript) or one options struct (Go). An exported function takes no boolean parameter; it takes an options field with a name. <!-- @rule RL-6cd9 -->
- Callbacks nest at most 2 deep. <!-- @rule RL-006d -->
- A line is at most 100 characters in TypeScript and 120 in Go. <!-- @rule RL-cf12 -->
- One exported class or one concept per file, and the file is named after it: kebab-case for a module (`compile-plan.ts`), PascalCase for a file that holds one class (`LookupOrder.ts`). `index.ts` is the exception. <!-- @rule RL-0e83 -->
- A directory holds at most 12 source files before it is split into sub-directories. <!-- @rule RL-382b -->
- A block of 10 or more lines MUST NOT appear twice; a literal used in three files becomes one named constant. <!-- @rule RL-8b61 -->
- Return early: handle errors and edge cases first, and never write `else` after a `return`. <!-- @rule RL-8e0b -->
- Parameters are never reassigned or mutated; a function returns a new value instead. <!-- @rule RL-e61f -->
- No interface or abstract base with a single implementation, unless it is a driver seam (store, notifier, broadcaster, logger, model adapter, connector) named in `docs/instructions/architecture/`. <!-- @rule RL-f3a4 -->
- A subclass MUST NOT throw "not supported" or "not implemented" from a method it inherits. <!-- @rule RL-6bdb -->
- Behaviour varies by a subclass override or a driver package, never by a growing `switch` on a type string. A `switch` on the plan's step `kind` is allowed only in the compiler, the guard's executor and the living view. <!-- @rule RL-88c9 -->
- Framework code depends on a module's contract, never on a driver: nothing under `packages/baori`, `packages/view` or `runtime/` imports a `@baori/<module>-<driver>` package. <!-- @rule RL-567a -->
- A class a developer writes extends exactly one Baori base class directly; Baori's own inheritance is at most two levels deep. <!-- @rule RL-7dc9 -->
- Code that reads the clock, random numbers, the environment, the filesystem or the network sits behind one named seam (clock, config, store, connector), so everything else is pure and testable without fakes of the platform. <!-- @rule RL-ea39 -->
- A class that extends a Baori base class (`Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Event`, `Agent`, `Memory` or `Knowledge`) lives under an `app/` folder. `packages/`, `runtime/` and any `fixtures` or `__fixtures__` path are exempt. <!-- @rule RL-dfe9 -->
- A file under `app/<module>/` whose relative import reaches into another module `app/<other>/` gets a low-severity warning suggesting the move to `app/<kind>/`. It never stops a compile or a commit; an import of a shared kind folder, or inside one module, is fine. <!-- @rule RL-268f -->
- A file under an `app/**/tools/` folder makes no value import from `app/fakes/`; it reaches a fake through `this.connection('<name>')`. A type-only import passes, and test fixtures are exempt. <!-- @rule RL-0d75 -->
- .jscpd.json `format` covers every source language in the scanned paths, including javascript for the hand-written connector packages. <!-- @rule RL-4466 discovered:rd-20261116-025342 -->
