# Changelog — nx-bcat

## Unreleased

- Splatoon 2 24/7 Salmon Run shifts (`s2rotation/s2rotation.go`, `openpak/prds#800`): remove the 6-hour closed downtime gap between shifts in `CoopSetting.byaml` by closing gaps on active/upcoming template shifts (`EndDateTime = next.StartDateTime`) and generating newly appended shifts for the full 42 h / 48 h window.
- Tetris 99 named BCAT directory stubs (`nativebcat/service.go`, `openpak/prds#698`): always include `announce_info`, `event_info_02`, `setting_data`, and `theme_data_03` in `nx_data_010040600c5ce000` (with `data_list: []` when unpublished, merged with published files such as Maximus Cup `event_info_02/event.dat`). Prevents firmware `2122-0002` (`ResultTargetNotFound`) on Tetris 99's `RequestSyncDeliveryCacheWithDirectoryName` startup syncs.
- Splatoon 2 JP BCAT alias (`nativebcat/service.go`, `openpak/prds#613`): alias Japanese Splatoon 2 (`01003c700009c000`) alongside US (`01003bc0000a0000`) to the shared `0100f8f0000a2000` rotation, Salmon Run, and Splatfest dataset.

## v0.1.8 — 2026-12-14

- Handle termination during service restarts. Allow active requests up to six seconds to finish. Long-lived connections can close at the deadline.

## v0.1.5 -- 2026-11-05

- Native game data lists now carry `topic_id`, `service_status`, `na_required`, `test_distribution` and `required_application_version` before `directories`. The 23.0.1 bcat list parser fails the document at the start of `directories` unless the first four were read, and the sync then ends with 2122-0203 (seen on a real Switch with Tetris 99, whose title has no published data and got the empty list). Applies to every `nx_data_*` list, empty or not (openpak/prds#49).

## v0.1.4 -- 2026-11-03

- Every HTTP request now writes one access line to stderr: `http <method> <host> <path> -> <status> <ms>ms` (shared `nx-common/httplog`, vendored). The query string, headers and bodies are never logged; before, the request line carried the full URI including the query. `/healthz` is skipped.

## v0.1.3 — 2026-11-01

- Add `cmd/s2rotation`, a Splatoon 2 rotation generator (VSSetting_*.byaml, CoopSetting.byaml)
  with its own BYAML reader/writer; shipped in the image as `/app/s2rotation`. Monthly timer and
  service units in `deploy/`. See `docs/splatoon2-rotation.md`.
