# Upload Assistant Integration Feasibility

## Goal
Provide Upload Assistant's full workflow inside uplink-go so that library rows expose a "Upload" action with a guided UI. The integration must stay close to upstream so future Upload Assistant releases are easy to adopt, and credentials such as tracker announce URLs and API keys flow automatically from Uplink's settings.

## Current Repository State

- Upload Assistant's source tree is vendored under `third_party/upload-assistant` so upcoming glue code can shell out to the Python entry points without requiring a separate checkout. The directory mirrors the upstream repository (sans `.git`) and can be refreshed as needed with `rsync`/`git subtree` until automation lands.
- BDInfo/MediaInfo helper binaries are not committed directly (our tooling cannot transport binary payloads in patches). Run `python3 third_party/upload-assistant/tools/fetch_support_binaries.py` after checkout to download the exact executables from upstream when they are required.

## Key Facts
- Upload Assistant is a Python application that wraps MediaInfo/BDInfo generation, screenshot workflows, tracker metadata lookups, and torrent creation for dozens of private trackers. It depends on Python 3.9+, ffmpeg, mono (for BDInfo), MediaInfo, and several APIs configured via `data/config.py`. 【302760†L13-L86】
- uplink-go already provides a persisted YAML configuration surface (`/config/config.yaml`) that is editable from the Settings UI and injectable through environment variables. 【F:README.md†L33-L66】

## Recommended Approach

1. **Vendoring Strategy**
   - Keep Upload Assistant mirrored under `third_party/upload-assistant` and script a periodic sync (initially manual, later automated) so the copy stays aligned with upstream releases.
   - Mirror its `requirements.txt` and optional Docker entrypoints into a separate Uplink image layer so the Python environment is isolated from the Go runtime.
   - Introduce a small wrapper package (e.g. `internal/uploadassistant`) that shells out to Upload Assistant's CLI (`python3 upload.py "/path" --args`) with explicit environment management. 【302760†L88-L101】

2. **Automated Upstream Sync**
   - Wire a scheduled GitHub Action that runs `git submodule update --remote` (or `git subtree pull`) against `third_party/upload-assistant` and opens a PR containing upstream changes.
   - In the same workflow, run Upload Assistant's `test-run.yaml` job (or the relevant CLI smoke tests) inside Uplink's CI to detect breaking upstream changes early. 【302760†L1-L9】

3. **Config Bridging**
   - Extend `internal/config` structs to capture Upload Assistant specific values (announce URLs, tracker credentials, API tokens).
   - Persist those values alongside the existing Radarr/TMDB configuration so the UI can collect them once and reuse them for each upload request. 【F:README.md†L39-L66】
   - Generate a runtime `data/config.py` or pass equivalent environment variables before invoking Upload Assistant.

4. **UI Workflow**
   - Add an "Upload" button beside each library item. When clicked, open a modal that displays Upload Assistant's required prompts (target tracker, profile, screenshot preferences, etc.).
   - After confirmation, call a new Uplink endpoint that enqueues an Upload Assistant job (path + structured options).
   - Stream progress/logs back to the modal via Server-Sent Events or WebSockets so users can track the CLI output without leaving the UI.

5. **Job Execution Model**
   - Implement a lightweight job runner in Go that serialises Upload Assistant invocations, marshals CLI stdout/stderr, and stores artifacts (torrent file, generated description, screenshots) somewhere accessible to the frontend.
   - Respect Upload Assistant's prerequisite binaries by either bundling them in a Docker image layer or verifying they exist on the host before starting a job, with clear error messaging surfaced in the UI.

6. **Security & Secrets Handling**
   - Treat tracker announce URLs and API tokens as secrets: store them encrypted at rest (e.g. using `sops` or AES-GCM with a key derived from the existing configuration secret) and never log them verbatim.
   - When generating temporary config files for Upload Assistant, ensure they are written to a private directory with restrictive permissions and wiped after use.

## Open Considerations
- **Cross-platform dependencies:** Upload Assistant's reliance on mono/ffmpeg/MediaInfo means the Docker image must grow or the application must provide host prerequisites validation.
- **Resource usage:** screenshot generation and BDInfo parsing can be CPU intensive; integrate job queue limits to prevent saturating the host running uplink-go.
- **Long-running updates:** Because upstream moves quickly, budget maintenance time for periodic syncs and to reconcile any breaking CLI flag changes.

With this approach Uplink can ship a curated Upload Assistant experience while still inheriting upstream fixes via automated syncs and isolated Python tooling. Users interact solely through the new UI workflow, and their tracker credentials flow from the existing settings store directly into each Upload Assistant job.
