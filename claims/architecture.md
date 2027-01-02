# Architecture

Acyclic internal package layers, confined third-party dependencies, and verified system boundaries.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     1 |           1 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                                     | Title                                                                                      | Source                                                                                        |
| ------------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------- |
| [implemented] | [ARCH-LAYERS](#arch-layers-internal-packages-follow-a-strict-one-way-layer-dag-with-confined-third-party-dependencies) | Internal packages follow a strict one-way layer DAG with confined third-party dependencies | [`claim_architecture_test.go`](../claim_architecture_test.go) (`TestClaimArchitectureLayers`) |

## ARCH-LAYERS: Internal packages follow a strict one-way layer DAG with confined third-party dependencies

Production Go packages stay strictly acyclic from `cmd/fmind` down to `internal/errs` and `internal/textguard`, keeping transport, content, error, and terminal-guard packages stdlib-only.

Steps:

- [x] packages: Package Layers

Metadata:

- Status: [implemented]
- Source: [`claim_architecture_test.go`](../claim_architecture_test.go) (`TestClaimArchitectureLayers`)
- Tags: `architecture` `cli`
- Diagrams: [Packages](diagrams/packages.md)
