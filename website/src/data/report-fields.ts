/**
 * Field names and types come from Outpost (src/data/outpost/api.json).
 * The handbook check catches missing and obsolete descriptions.
 */
export const fields: Record<string, Record<string, string>> = {
  report: {
    schema: 'Format of this JSON report. This build writes 1.',
    command: 'Command that produced the report, without arguments.',
    selector: 'Exact component or script requested in a scoped status report.',
    exit_code: 'Result Outpost assigned before writing the report.',
    complete: 'True when inspection finished, even if it found problems.',
    plan_id: 'Review ID from a complete root plan with trusted files and pending work.',
    files_only_eligible: 'Present only with a plan ID and only when every pending row qualifies for apply --files-only. Always true when present.',
    extra_components: 'Names of custom components in declaration order. Empty on the stock build.',
    findings: 'Doctor checks in display order. An unsupported host gets just the platform finding. Absent if the doctor stops before reporting. On info, only the checks of host capacity that didn’t pass.',
    measurements: 'Optional readings from doctor and info. The object can be empty. Filesystem paths without readings are omitted.',
    summary: 'Counts for the selected rows of a complete status report.',
    resources: 'Plan or status rows in inspection order. Absent if inspection never started.',
    operations: 'Compiled operations sorted by ID, or just the requested one. Can be empty.',
    version: 'Outpost release string, on version and info.',
    config_schema_version: 'Accepted TOML schema number, on version only.',
    status_selectors: 'Kinds of status arguments this build understands, on version only.',
    target: 'Platform requirements compiled into the program, on version only.',
    os: 'Distribution ID of the server, on info only.',
    release: 'Release number of the distribution, on info only.',
    architecture: 'Architecture dpkg reports, on info only.',
    systemd_pid1: 'True if systemd runs as process 1, on info only.',
    actor: 'Account that ran info, one of root, developer or other.',
    trusted_inputs: 'True if the running executable and the configuration both passed the trust check, on info only.',
    tools: 'Enabled workbench tools and the developer helpers in this build, on info only.',
    jobs_status: 'How to read jobs, one of available, not_configured or unavailable. On info only.',
    jobs: 'Active and finished jobs of the developer, active ones first. Null unless jobs_status is available. On info only.'
  },
  summary: {
    total: 'Number of resource rows in this snapshot.',
    pending: 'Rows with work for apply.',
    current_attention: 'Attention rows without the history_only flag, including failed attempts behind a guard.',
    history_only: 'Attention rows due solely to a completed, failed operation.',
    waiting: 'Rows flagged as waiting, including any that also need attention.',
    skipped: 'Rows a guard kept Outpost from inspecting, excluding waiting guards.',
    preserved: 'Rows flagged as leaving an existing entry in place.',
    key_warnings: 'Rows with a developer SSH key warning. Omitted at zero.'
  },
  resource: {
    component: 'Name of the component that declared this resource.',
    id: 'Resource identifier. For a script, its full component/name.',
    state: 'First applicable state in order of priority, from error to present.',
    message: 'Explanation for the reader. May include several lines or be empty.',
    waiting: 'A prerequisite or manual review is outstanding.',
    skipped: 'A guard gave a reason to skip inspection without waiting.',
    preserved: 'Outpost identified an occupied path or foreign launcher to leave alone.',
    replaces: 'A pending change would replace an owned file or script.',
    key_warning: 'The existing developer’s default authorized_keys is missing_or_empty or unavailable.',
    installed_version: 'Version inferred from a single verified managed launcher.',
    firewall_configured: 'UFW is already enabled in its configuration and passed the baseline defaults check.',
    script_kind: 'For compiled scripts, setup, check or operation, even behind a guard.',
    as: 'Account declared for the script, root or developer.',
    check: 'Assessed probe result, healthy, unhealthy or unavailable. Absent if unassessed.',
    last: 'Latest attempt on a successfully inspected operation row in status. Empty object if no record exists.',
    history_only: 'A completed failed attempt alone accounts for this row’s attention.',
    create_files: 'Paths directly requested for creation in a pending plan row.',
    replace_files: 'Paths directly requested for replacement in a pending plan row.',
    requested_packages: 'Missing packages requested directly in a pending plan row, excluding dependencies added by apt.',
    may_run_setup: 'A pending setup row may run its body if the check is unmet during a standard apply.'
  },
  operation: {
    id: 'Exact component/name accepted by run.',
    summary: 'Author’s short description of the operation.',
    as: 'Account for the body, root or developer.',
    timeout: 'Time limit for each call, formatted as a Go duration.',
    effect: 'Declared effect of the body alone, read-only, changes, destructive or unknown.',
    stdin: 'What the author expects on standard input.',
    output: 'What the author says the operation may print.',
    prerequisites: 'What the author asks you to check before running it.',
    verify: 'How the author suggests confirming the result.',
    has_check: 'True if the operation declares a companion check for status.',
    requires_root: 'True for every run, including bodies that run as the developer.',
    records_attempt: 'True for every operation. Even a read-only body requires an attempt record before dispatch.'
  },
  finding: {
    title: 'Name of the doctor check.',
    status: 'Check result, one of pass, warn, fail, unknown or skip.',
    message: 'What the check found and any suggested action.'
  },
  measurements: {
    filesystems: 'Readings by path for /, /var, /home and /tmp. Each includes available_bytes and, when known, used_percent and inodes_used_percent.',
    online_cpus: 'Number of CPUs online on the server. A login or a job can be limited to fewer.',
    mem_total_kib: 'Total memory the kernel reports, in KiB.',
    mem_available_kib: 'Estimated memory available to new work on the host, in KiB.',
    swap_total_kib: 'Total active swap in KiB. Zero means no active swap.',
    swap_free_kib: 'Free swap in KiB, reported together with the total.',
    oom_kills_since_boot: 'Number of processes the kernel has killed for lack of memory since boot.',
    inotify_max_user_watches: 'Maximum inotify watches per user.',
    inotify_max_user_instances: 'Maximum inotify instances per user.',
    cpu_some_avg60: '60-second average percentage of time at least one task waited for CPU time.',
    io_some_avg60: '60-second average percentage of time at least one task stalled on input or output.',
    io_full_avg60: '60-second average percentage of time all non-idle tasks stalled on input or output.',
    memory_some_avg60: '60-second average percentage of time at least one task stalled on memory.',
    memory_full_avg60: '60-second average percentage of time all non-idle tasks stalled on memory.',
    failed_units: 'Failed systemd units, when systemd is PID 1 and the count is available.',
    pending_updates: 'Upgradable package and architecture pairs across all origins in local apt lists, if counted with --updates.',
    ufw_enabled: 'Enabled flag read from the installed UFW configuration, independent of live rules.',
    ipv4_input_policy: 'Live IPv4 INPUT default, drop or accept, when both policies are known.',
    ipv6_input_policy: 'Live IPv6 INPUT default, drop or accept, when both policies are known.'
  },
  last: {
    started: 'Attempt start in UTC, formatted as RFC 3339. Absent without a record.',
    exit_code: 'Recorded result from 0 through 255. Absent until a result is recorded.'
  },
  tool: {
    name: 'Name of the workbench tool or the helper command.',
    state: 'One of installed, missing, drifted, preserved, skipped, waiting or unknown.',
    version: 'Version inferred from a verified managed launcher. Omitted for helpers.'
  },
  job: {
    name: 'Name chosen when the job was started.',
    job_id: 'ID of this one start, 32 lowercase hexadecimal characters.',
    state: 'One of starting, running, stopping, succeeded, failed or timeout.'
  }
};
