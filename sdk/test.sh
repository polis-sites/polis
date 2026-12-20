#!/bin/sh
# Runs the SDK packages' tests with no install: links the workspace packages
# where Node resolves them, then runs every test file.
set -e
cd "$(dirname "$0")"
mkdir -p node_modules/@polis-pub
ln -sfn ../../packages/sdk node_modules/@polis-pub/sdk
ln -sfn ../../packages/next node_modules/@polis-pub/next
exec node --test packages/*/test/*.test.js
