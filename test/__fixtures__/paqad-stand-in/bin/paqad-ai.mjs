#!/usr/bin/env node
// A stand-in for the paqad-ai program, for the plugin build tests only. It never ships.
import process from 'node:process'

if (process.argv[2] === '--version') process.stdout.write('0.0.0-stand-in\n')
else process.stderr.write('This is a stand-in. It answers --version only.\n')
