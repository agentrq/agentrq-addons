# Copyright 2026 Contextual, Inc. https://agentrq.com
# This notice may not be modified or removed.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
#
# A test host for deploy/test/e2e.sh: Ubuntu with systemd as PID 1, booted as
# a privileged container, as a server boots. setup.sh installs everything
# else (Docker, cryptsetup), as on a server.
FROM ubuntu:26.04

# Services start when installed (the image's policy-rc.d forbids it), and a
# container's /dev, which has no loop device nodes, gets them at boot.
RUN rm -f /usr/sbin/policy-rc.d \
	&& apt-get update -qq \
	&& DEBIAN_FRONTEND=noninteractive apt-get install -y -qq systemd systemd-sysv dbus iproute2 curl ca-certificates kmod >/dev/null \
	&& rm -rf /var/lib/apt/lists/* \
	&& rm -f /etc/systemd/system/multi-user.target.wants/* /lib/systemd/system/sysinit.target.wants/systemd-firstboot.service \
	&& printf '%s\n' '[Unit]' 'Description=Loop device nodes (a test container has none)' 'DefaultDependencies=no' 'Before=sysinit.target' \
		'[Service]' 'Type=oneshot' \
		'ExecStart=/bin/sh -c "for i in $(seq 0 255); do [ -e /dev/loop$i ] || mknod -m 0660 /dev/loop$i b 7 $i; done"' \
		'[Install]' 'WantedBy=sysinit.target' >/etc/systemd/system/loop-nodes.service \
	&& systemctl enable loop-nodes.service

STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
