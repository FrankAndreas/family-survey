#!/usr/bin/env bash
# The memory a backend uses: VmRSS, VmSwap and their sum from /proc/<pid>/status (swap counted, so a process pushed
# out to swap doesn't look small). For a container, its main process (on a NAS: run it with sudo).
#   scripts/measure-memory.sh <pid|container>
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "usage: $0 <pid|container>" >&2
    exit 2
fi
if [[ "$1" =~ ^[0-9]+$ ]]; then
    pid="$1"
else
    pid="$(docker inspect -f '{{.State.Pid}}' "$1")"
    if [ "$pid" = 0 ]; then
        echo "container $1 is not running" >&2
        exit 1
    fi
fi

status="/proc/$pid/status"
if [ ! -r "$status" ]; then
    echo "cannot read $status" >&2
    exit 1
fi
awk -v pid="$pid" '
    /^Name:/ { name = $2 }
    /^VmRSS:/ { rss = $2 }
    /^VmSwap:/ { swap = $2 }
    END {
        printf "%s (pid %s)\n", name, pid
        printf "VmRSS   %8d kB  %7.1f MiB\n", rss, rss / 1024
        printf "VmSwap  %8d kB  %7.1f MiB\n", swap, swap / 1024
        printf "sum     %8d kB  %7.1f MiB\n", rss + swap, (rss + swap) / 1024
    }' "$status"
