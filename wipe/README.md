```
quay.io/tinkerbell/actions/wipe:latest
```

This action clears the metadata of the block devices you name, so that a machine can be reused
(for example by a Cluster API deprovision Task, before the Hardware is released). For each disk it:

1. optionally discards the whole device (`BLKDISCARD`),
2. zeroes the first and last `ZERO_MIB` MiB of every partition (filesystem superblocks, LVM labels, RAID metadata),
3. zeroes the first and last `ZERO_MIB` MiB of the whole disk (MBR, primary and backup GPT, ZFS labels),
4. flushes to disk and asks the kernel to re-read the partition table.

It does not overwrite the whole disk and is not a secure erase.

> **Warning:** this destroys data. There is deliberately no "all disks" mode: `DEST_DISKS` must
> list every device explicitly. Device names such as `/dev/sda` and `/dev/nvme0n1` can change
> between boots, so prefer stable paths such as `/dev/disk/by-id/...`, and never point this at the
> disk the Action environment itself runs from. Try `DRY_RUN: "true"` first.

## Environment variables

| Variable     | Required | Default | Description |
|--------------|----------|---------|-------------|
| `DEST_DISKS` | yes      |         | Comma-separated block devices, for example `/dev/nvme0n1,/dev/disk/by-id/ata-XYZ`. Symlinks are resolved. Empty or missing is an error. |
| `ZERO_MIB`   | no       | `1`     | MiB zeroed at the start and at the end of each partition and of each disk. Targets smaller than twice this are zeroed entirely. |
| `DISCARD`    | no       | `true`  | Issue `BLKDISCARD` on the whole device first. "Not supported" is logged and ignored; other errors fail. |
| `DRY_RUN`    | no       | `false` | Log what would be done and change nothing. |

## Safety checks

Before anything is written, every device is checked, and if any check fails the whole run fails
without writing. A device must be a block device and a whole disk (not a partition), must not be
read-only, and neither it nor any of its partitions may be mounted or used as swap.

## Example

```yaml
apiVersion: tinkerbell.org/v1alpha2
kind: Task
metadata:
  name: deprovision
spec:
  actions:
  - name: wipe disks
    image: quay.io/tinkerbell/actions/wipe:latest
    timeoutSeconds: 300
    environment:
      DEST_DISKS: /dev/disk/by-id/nvme-EXAMPLE-SERIAL,/dev/disk/by-id/ata-EXAMPLE-SERIAL
      ZERO_MIB: "1"
      DISCARD: "true"
      DRY_RUN: "false"
```

The field names of the Action in your Tinkerbell version may differ; the `image` and
`environment` are what matter. This Action needs access to the raw block devices, so it only works
where Actions run privileged, which is the case for the docker and containerd agent runtimes.
