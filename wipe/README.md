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
>
> The privileged docker and containerd runtimes do not populate `/dev/disk/by-id` (or other udev
> symlinks) inside the Action container, so by-id paths fail, safely, with "no such file" unless the
> Task mounts the host's `/dev` (`volumes: ["/dev:/dev"]`, see the example).

## Environment variables

| Variable     | Required | Default | Description |
|--------------|----------|---------|-------------|
| `DEST_DISKS` | yes      |         | Comma-separated block devices, for example `/dev/nvme0n1,/dev/disk/by-id/ata-XYZ`. Symlinks are resolved. Empty or missing is an error. |
| `ZERO_MIB`   | no       | `1`     | MiB zeroed at the start and at the end of each partition and of each disk, at most `1024`. Targets smaller than twice this are zeroed entirely. |
| `DISCARD`    | no       | `true`  | Issue `BLKDISCARD` on the whole device first. "Not supported" is logged and ignored; other errors fail. |
| `DRY_RUN`    | no       | `false` | Log what would be done and change nothing. |

## Safety checks

Before anything is written, every device is checked, and if any check fails the whole run fails
without writing. A device must be a block device and a whole disk (not a partition), must not be
read-only, and neither it nor any of its partitions may be mounted, used as swap, or have holders
(an active device-mapper, LVM, md or crypt device on top of it; the holder is named in the error).

The Action's own `/proc/self/mountinfo` only shows its container's mounts, and btrfs and ZFS report
anonymous device numbers, so those checks can miss a mount on the host. Therefore every disk and
each of its partitions is also opened with `O_EXCL`, which the Linux kernel refuses with `EBUSY`
when the device (or, for a whole disk, any partition) is mounted, used as swap or held by
device-mapper or md, in any namespace. A busy device, or one that cannot be opened at all (for
example no medium), refuses the whole run. All handles are opened before the first write, and the
whole-disk handles are kept for writing. `DRY_RUN` performs the same opens (and closes them again),
so a dry run reports a busy disk.

Guarantee and limit: if any disk is refused, nothing is written to any disk. Once writing has
started, an error from one disk (for example a failing discard) stops the run, and disks already
processed stay wiped.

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
    volumes:
    - /dev:/dev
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
