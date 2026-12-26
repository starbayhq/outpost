# A tour of the Go code

Follow one change through Starbay Outpost from inspection to apply. The core component proposes linking `/usr/local/bin/fd` to the executable installed by Ubuntu’s `fd-find` package. Follow that link through the code in this order.

1. **The system boundary.** Open [`system.Facts` and `system.System`](../internal/system/system.go). Look for `Lstat` and `Readlink` on the read interface, then `SymlinkAtomic` on the write interface. The Linux implementation operates on the server. Tests can supply the same facts from an [in-memory host](../internal/system/systemtest/).
2. **A resource inspects and applies.** Read [`Symlink`](../internal/resources/symlink.go). Its ID identifies the plan row. Inspection checks the parent and the entry itself. A missing entry needs work. An existing entry stays in place, even when it points somewhere else. Apply checks again and verifies the target before creating the link.
3. **A component orders its resources.** In [the core component](../internal/components/core.go), the package installation precedes the link. That order lets apt supply the target before the link needs it.
4. **The engine plans, then applies.** Read [plan inspection](../internal/engine/plan.go), then [apply](../internal/engine/apply.go). Apply acquires the lock, prints the plan, obtains confirmation for pending work and rechecks each pending resource. If a run stops partway through, the next plan inspects what is on the machine.
5. **The CLI connects the pieces.** Start at the [stock executable](../cmd/starbay-outpost/main.go), follow [`outpost.Main`](../outpost.go) to [the CLI](../internal/cli/), and trace `plan`. The command reads the configuration, composes the components and passes a read-only view to the engine. Compare the link in [the first plan](../internal/cli/testdata/fresh-cloud-plan.txt) with [the plan after apply](../internal/cli/testdata/fresh-cloud-clean-plan.txt).

For a custom binary, read [the webapp example](../examples/webapp/) alongside [Build on Outpost](build-on-outpost.md). An [extension](extensions.md) supplies reusable components or resources to a custom build.

## Focused checks

Run these from the repository root while editing. With dependencies cached, `export GOWORK=off GOPROXY=off GOTOOLCHAIN=local` keeps Go checks offline and independent of a surrounding workspace.

| Change | Start here | Check |
| --- | --- | --- |
| Host support | [Porting checklist](porting.md), [target data](../internal/distro/ubuntu.go), [package commands](../internal/system/apt.go) | `go test -count=1 ./internal/distro ./internal/platform ./internal/system ./internal/doctor ./packaging` |
| Status, interactive views and JSON | [Command selection](../internal/cli/configured.go), [report fields](../internal/cli/json.go), [browser](../internal/cli/interactive.go) | `go test -count=1 ./internal/cli ./internal/output` |
| Plan and apply | [Engine](../internal/engine/), [resources](../internal/resources/) | `go test -count=1 ./internal/engine ./internal/resources` |
| Workbench and host queries | [Components](../internal/components/), [system boundary](../internal/system/) | `go test -count=1 ./internal/components ./internal/system` |
| Extension scripts on Linux | [User manager](../extensions/usermanager/) | `go test -count=1 ./extensions/usermanager`, `bash extensions/usermanager/scripts_test.sh` and `python3 -IB extensions/usermanager/scripts_test.py` |
| Agent tools | [Agent build](../cmd/agent-outpost/), [extensions](extensions.md#agent-build) and [guest scenario](../tests/integration/scenarios/11-agents.sh) | `go test -count=1 ./cmd/agent-outpost ./extensions/...` and, on Linux, `for check in extensions/*/*_test.py; do python3 -IB "$check" || break; done` |
| Personal starter | [Example module](../examples/personal/) | `go -C examples/personal test -count=1 ./...` |

For read-only reports, clear the [fake host](../internal/system/systemtest/fake.go)'s `Calls` after setup, compare which queries the command issued and check that `Mutations()` is empty. Run the [full checks](../CONTRIBUTING.md#run-the-checks) before review.
