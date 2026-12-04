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
read-only, and neither it nor any of its partitions may be mounted, used as swap, or have holders
(an active device-mapper, LVM, md or crypt device on top of it; the holder is named in the error).

## Example

A `tinkerbell.org/v1alpha2` Task:

```yaml
apiVersion: tinkerbell.org/v1alpha2
kind: Task
metadata:
  name: wipe-disks
  namespace: tinkerbell
spec:
  actions:
  - name: wipe disks
    image: quay.io/tinkerbell/actions/wipe:latest
    timeoutSeconds: 300
    env:
      DEST_DISKS: /dev/disk/by-id/nvme-EXAMPLE-SERIAL,/dev/disk/by-id/ata-EXAMPLE-SERIAL
      ZERO_MIB: "1"
      DISCARD: "true"
      DRY_RUN: "false"
```

This Action needs access to the raw block devices, so it only works where Actions run privileged,
which is the case for the docker and containerd agent runtimes.

## Use with Cluster API Provider Tinkerbell

CAPT runs a TinkerbellMachine's `spec.deprovision` Tasks on its Hardware when the machine is
deleted, before the Hardware is powered off and released. Each entry is either a reference to a
Task you manage (`taskRef`) or an inline Task (`taskInline`):

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1beta2
kind: TinkerbellMachineTemplate
metadata:
  name: workers
spec:
  template:
    spec:
      deprovision:
        timeoutSeconds: 1800
        tasks:
        - name: wipe
          taskRef:
            name: wipe-disks
            namespace: tinkerbell
```

or inline, taking the first storage device from the Hardware instead of a fixed path:

```yaml
      deprovision:
        tasks:
        - name: wipe
          taskInline:
            actions:
            - name: wipe disks
              image: quay.io/tinkerbell/actions/wipe:latest
              timeoutSeconds: 300
              env:
                DEST_DISKS: "{{ (index .hardware.spec.storageDevices 0).name }}"
```

Check that the Hardware's device list names the disks you mean to erase before using the inline form.
