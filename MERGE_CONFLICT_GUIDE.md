# Merge conflict resolution guide

When resolving the outstanding conflicts for this branch, keep the "incoming"
version (the changes introduced by this branch) for every conflicted file.
Those versions align with the refactor that added the Radarr/TMDB/OMDb
integrations, the dark Autobrr-inspired UI, and the new 8055 default listener.

## `README.md`
Accept the incoming version. It documents the new quick-start flow, highlights
the default web UI on port 8055, and explains the Radarr connectivity check and
adult-content auditing features that ship with this branch.

## `go.mod`
Accept the incoming version. The module is intentionally dependency-free aside
from the Go standard library, and the incoming file reflects that clean state.

## `cmd/uplink/main.go`
Accept the incoming version. It wires the refactored HTTP server into a
context-aware bootstrap that binds to the shared `ListenAddr()` helper and shuts
down gracefully when the process receives SIGINT/SIGTERM.

## `internal/httpserver/server.go`
Accept the incoming version. It centralises the default `8055` listener, loads
HTML templates from the overridable template directories, registers the Radarr
connectivity endpoints, and exposes handler accessors so `cmd/uplink/main.go`
can mount the server without additional reflection.
