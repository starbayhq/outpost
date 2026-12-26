/**
 * What each finding of `starbay-outpost doctor` looks at, and what to do when it isn't a pass.
 *
 * Their titles come from Outpost (src/data/outpost/facts.json). `pnpm check:handbook` fails when one
 * of them has no explanation here, or when an explanation is left over.
 */
export const findings: Record<string, { looks: string; act: string }> = {
  Platform: {
    looks: 'Linux, the Ubuntu release and the architecture reported by dpkg. Ubuntu 26.04 on amd64 passes.',
    act: 'Use Ubuntu Server 26.04. On arm64, opt in only if you accept experimental support.'
  },
  Systemd: {
    looks: 'Systemd must run as process 1 and report a running system to pass. A different process in its place fails the check.',
    act: 'Check systemctl status. Allow a boot to finish. Host changes require systemd as process 1.'
  },
  Configuration: {
    looks: 'Invalid settings fail. A valid file can still earn a warning for ownership or permissions.',
    act: 'Check the reported setting. Root should own the file and all its parents. Neither group nor others should have write access.'
  },
  'Developer account': {
    looks: 'The login name, user ID, shell and home. A missing account can pass if Outpost can create it.',
    act: 'Check the account and its home. For a missing account, review the creation setting and proposed home path.'
  },
  'Developer sudo': {
    looks: 'A clear denial passes. Listed sudo privileges raise a warning.',
    act: 'Review the permissions as root. Keep administrative work in a separate login.'
  },
  'Root SSH': {
    looks: 'The PermitRootLogin and PasswordAuthentication settings that sshd reports for root.',
    act: 'Keep root connected and your recovery console open. Test a second login as the developer with a key.'
  },
  Firewall: {
    looks: 'UFW installation, settings and live IPv4 and IPv6 input policies. Both policies must be DROP to pass.',
    act: 'Review allowed ports and test access from outside. Keep SSH and console access open while reviewing rules.'
  },
  Disk: {
    looks: 'Free space and the share of space and file entries (inodes) used on /, /var, /home and /tmp.',
    act: 'Find which folders are growing. If inodes run low, look for large numbers of small files.'
  },
  Memory: {
    looks: 'Linux’s estimate of memory available for new work. Below 512 MiB triggers a warning.',
    act: 'Check which processes use the most memory before starting another build.'
  },
  Swap: {
    looks: 'How much swap is active and how much is free. No swap or none left raises a warning.',
    act: 'Check memory use and limit simultaneous builds.'
  },
  'OOM kills': {
    looks: 'Processes the kernel killed for lack of memory since the last boot. Any kill raises a warning.',
    act: 'Compare the count before and after a job on the same boot. Check the kernel log to identify the process.'
  },
  'Memory pressure': {
    looks: 'The 60-second averages for time spent waiting for memory.',
    act: 'Run fewer builds at once and check again after a minute.'
  },
  'CPU pressure': {
    looks: 'How often tasks waited for CPU time over the past minute.',
    act: 'Reduce the number of workers in a build and compare the next reading.'
  },
  'I/O pressure': {
    looks: 'The 60-second averages for tasks waiting on input or output.',
    act: 'Look for competing disk activity such as large builds and backups.'
  },
  'File watches': {
    looks: 'Per-user limits for inotify watches and instances. A limit below 524,288 watches or 128 instances raises a warning.',
    act: 'Exclude generated folders from file watchers. Check how many watchers are already running.'
  },
  'Failed units': {
    looks: 'The system manager’s count of failed units. Any failed unit raises a warning. User services are counted separately by their own manager.',
    act: 'Run systemctl --failed as root and read the logs of each failed unit.'
  },
  'Apt and dpkg': {
    looks: 'A successful, quiet dpkg audit passes. Messages from a completed audit mean failure.',
    act: 'Run dpkg --audit as root. Resolve incomplete installations before using apt.'
  },
  'Security updates': {
    looks: 'Whether unattended upgrades are installed and scheduled, with an allowed source that covers the release’s entire security suite.',
    act: 'Review the schedule and allowed sources, or arrange to install security updates yourself.'
  },
  Reboot: {
    looks: 'A warning means /run/reboot-required exists. Its absence passes.',
    act: 'Confirm the request, save work and pick a time when running sessions can end.'
  },
  'Pending updates': {
    looks: 'With --updates, each upgradable package counts once per architecture. Any update raises a warning.',
    act: 'Check the age of the lists. Run apt list --upgradable as root to see the packages.'
  }
};
