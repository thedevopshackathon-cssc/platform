#!/usr/bin/env bash
# One-time server hardening. Run on the VM as the normal user: bash harden.sh
#  - installs all pending updates (kernel updates need a reboot afterwards; never do that on event day)
#  - fail2ban against password guessing on SSH
#  - SSH: no root login, key only, few tries
set -euo pipefail

sudo apt-get update -y
sudo DEBIAN_FRONTEND=noninteractive apt-get upgrade -y
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y fail2ban unattended-upgrades

sudo tee /etc/ssh/sshd_config.d/99-hackathon-hardening.conf > /dev/null <<'CONF'
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
MaxAuthTries 6
LoginGraceTime 30
CONF
# Check the config before reloading, so a typo cannot lock everyone out.
sudo sshd -t
sudo systemctl reload ssh

sudo tee /etc/fail2ban/jail.d/sshd.local > /dev/null <<'CONF'
[sshd]
enabled = true
maxretry = 4
findtime = 10m
bantime = 1h
CONF
sudo systemctl enable --now fail2ban
sudo systemctl restart fail2ban

echo "harden: done."
if [ -f /var/run/reboot-required ]; then echo "harden: a reboot is needed for the new kernel. Do it when nobody is playing."; fi
