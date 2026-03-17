# Backup Schedule Resource

This resource creates and manages scheduled backup jobs on a Proxmox VE cluster.
Backup jobs are cluster-wide resources managed via the `/cluster/backup` API endpoint.

## Example Usage

```hcl
# Back up two specific VMs every night at 02:00
resource "proxmox_backup_schedule" "nightly" {
  schedule = "daily 2:00"
  storage  = "local"
  mode     = "snapshot"
  compress = "zstd"
  vmid     = "100,101"

  prune_backups = "keep-last=7,keep-weekly=4"

  mailto           = "admin@example.com"
  mailnotification = "failure"
}

# Back up all VMs in a pool every Sunday at 01:00
resource "proxmox_backup_schedule" "weekly_pool" {
  schedule = "sun 1:00"
  storage  = "nfs-backups"
  pool     = "production"

  notes_template = "{{guestname}} - weekly"
  protected      = true
}

# Back up all guests on a specific node every day at 03:00, excluding one VM
resource "proxmox_backup_schedule" "all_guests" {
  schedule = "3:00"
  storage  = "local"
  all      = true
  node     = "pve01"
  exclude  = "999"

  prune_backups = "keep-last=3"
}
```

## Argument Reference

### Required

| Argument | Type | Description |
|----------|------|-------------|
| `schedule` | `string` | Backup schedule using Proxmox calendar event notation (e.g. `"sun 1:00"`, `"daily 2:00"`, `"3:00"`). See the [Proxmox documentation](https://pve.proxmox.com/wiki/Backup_and_Restore) for supported formats. |

### Optional

| Argument | Type | Default | Description |
|----------|------|---------|-------------|
| `storage` | `string` | — | Target storage for the backup. |
| `mode` | `string` | `"snapshot"` | Backup mode: `stop`, `suspend`, or `snapshot`. |
| `compress` | `string` | `"zstd"` | Compression algorithm: `0` (none), `lzo`, `gzip`, or `zstd`. |
| `enabled` | `bool` | `true` | Enable or disable the backup job. |
| `all` | `bool` | `false` | Back up all known guest systems on the host. |
| `vmid` | `string` | — | Comma-separated list of guest IDs to include (e.g. `"100,101,102"`). |
| `exclude` | `string` | — | Comma-separated list of guest IDs to exclude (requires `all = true`). |
| `node` | `string` | — | Only run the backup job on this node. |
| `pool` | `string` | — | Backup all guests belonging to the specified pool. |
| `notes_template` | `string` | — | Template string for backup notes (e.g. `"{{guestname}}"`). |
| `mailto` | `string` | — | Comma-separated list of email addresses to receive notifications. |
| `mailnotification` | `string` | `"always"` | When to send email notifications: `always` or `failure`. |
| `prune_backups` | `string` | — | Prune older backups using this specification (e.g. `"keep-last=3,keep-daily=7"`). |
| `bwlimit` | `number` | `0` | I/O bandwidth limit in KiB/s (`0` = unlimited). |
| `ionice` | `number` | `7` | CFQ ionice priority (0–8). Lower values mean higher priority. |
| `pigz` | `number` | `0` | Use pigz instead of gzip when `N > 0`. `N=1` uses half of cores, `N > 1` uses N threads. |
| `zstd` | `number` | `1` | Zstd thread count. `N=0` uses half of available cores, `N > 0` uses N threads. |
| `protected` | `bool` | `false` | If `true`, mark created backups as protected. |

## Import

Existing backup schedule jobs can be imported using the Proxmox backup job ID:

```sh
terraform import proxmox_backup_schedule.nightly backup-XXXXXXXXXX
```
