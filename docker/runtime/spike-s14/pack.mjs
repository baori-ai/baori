#!/usr/bin/env node
import process from 'node:process'
import { pipeline } from 'node:stream/promises'
import { createZstdCompress } from 'node:zlib'

// Compresses a tar stream on standard input into the source.tar.zst a release uploads, on standard output. The Go
// standard library has no zstd writer, so the builder's Docker proofs pack their sources through this.

await pipeline(process.stdin, createZstdCompress(), process.stdout)
