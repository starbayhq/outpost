// This file keeps the website out of Outpost's Go module, so ./... skips it
// and custom builds don't download it. Nothing is built from here. The tests
// in scripts/facts run inside a copy of Outpost. See scripts/facts.mjs.
module github.com/starbayhq/outpost/website
