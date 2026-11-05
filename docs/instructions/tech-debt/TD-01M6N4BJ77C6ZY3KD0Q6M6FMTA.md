---
id: "TD-01M6N4BJ77C6ZY3KD0Q6M6FMTA"
title: "The text read of a tool file keeps known limits"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/baori/src/project/code-text.ts"
  - "packages/baori/src/project/tool-classes.ts"
found_in:
  change: "01M6M0S0BRKD7AAA05CCWMZWSH"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "39f44d62-e777-498b-813f-ecce708d20fd"
created_at: "2026-11-05T05:54:22.548Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The text read of a tool file (`packages/baori/src/project/tool-classes.ts`, `code-text.ts`) keeps these limits. Each was proved by a probe in the final review of the repository restructure. A sweep of 7288 real files against the TypeScript parser, with 987 keyed classes and 281 sure ones, found none of them in real code: no class lost its key and no key was wrongly sure.

1. Regular expression context. `opensRegex` looks at the raw text before a slash, so a regular expression after a closing bracket, after the word `default` or after a comment reads as a division. If it holds a quote or a tick the file usually falls safely to loose keys, as `ajv/lib/runtime/quote.ts` does. If it holds `/*` and a later comment closes it, or holds a paired quote, the walk stays certain and is wrong: a class is hidden and a connection naming it stops, or text in a string reads as a class and two such files clash.
2. Forged sure keys. These read a private class as exported or its base as Baori's Tool, and two such files clash: `import.meta.url` with no semicolon before `export { Tool } from 'baori'` beside a local `class Tool`, an import inside a `declare module` block, and an export list inside a namespace. A regular expression holding `}` after a closing bracket also makes a namespace class read as top level.
3. A misread file loses a class whose generics default holds a brace before `extends`, as `class A<T = { a: 1 }> extends Tool`.
4. Escapes under NFR-5. A file with `x! / 2` or `i++ / 2` reads the slash as a regular expression, falls to loose keys and so leaves the clash check. A symlinked tool file gives no key, while a symlinked folder of tools is read. `let` and object holders of a nameless class give only the file name.
5. Odd input. Templates nested about 2000 deep throw a raw RangeError. A file over 512 MB and a file with no read permission stop with the raw Node error, not a catalog code. The misread path costs about 4 seconds per MB on a file made of the word class or of spaces after it. It is linear, so it does not hang. No test bounds the read's time, because a wall-clock limit failed under coverage and load, so a slowdown would show only as a slow run.
6. A false loose key. A nameless class after `const a = 1` with no semicolon also gives the key `a`. A loose key only satisfies a connection, so the one effect is that a connection naming `a` is not refused.
7. False connection stops that remain. A tool file with no class, such as `export { Lookup } from './impl.js'` or `export const Find = makeTool()`, adds no key, so a connection naming that tool is refused unless the compiled plan uses it. A comment inside a name, written `class Look/* x */up`, gives the loose key `look`. A bare identifier line, `const k = abstract` with no semicolon, makes the next class read as abstract. `import { class as c }` gives a stray loose key `as`.

## Why it is not a fix for this change

NFR-5 accepts a text read with limits, and a real parser is not an option here since typescript is only a root dev dependency. Every item needs an unlikely form, or fails towards a loose key.

## What to do

Move the read to a real parser if a project ever hits one of these. Item 1 for comments alone needs only the last significant token kept during the walk. Item 5 for nesting needs a depth limit that returns not certain.
