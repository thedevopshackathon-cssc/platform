#!/usr/bin/env bash
# Creates the network and one VM on Oracle Cloud with the OCI command line tool.
# Safe to run again: anything that already exists (matched by name) is reused.
#
# Before running, sign in once:  oci session authenticate --region <region> --profile hackathon
# Settings (all optional, shown with their defaults):
#   OCI_BIN=oci  OCI_PROFILE=hackathon  NAME_PREFIX=hackathon  VM_NAME=hackathon-web
#   VM_SHAPE=VM.Standard.E4.Flex  VM_OCPUS=2  VM_MEMORY_GB=8  VM_DISK_GB=60
#   SSH_KEY=~/.ssh/hackathon_oci   (created if missing)
set -euo pipefail

OCI_BIN="${OCI_BIN:-oci}"
PROFILE="${OCI_PROFILE:-hackathon}"
PREFIX="${NAME_PREFIX:-hackathon}"
VM_NAME="${VM_NAME:-hackathon-web}"
VM_SHAPE="${VM_SHAPE:-VM.Standard.E4.Flex}"
VM_OCPUS="${VM_OCPUS:-2}"
VM_MEMORY_GB="${VM_MEMORY_GB:-8}"
VM_DISK_GB="${VM_DISK_GB:-60}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/hackathon_oci}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Every call goes through this helper so the profile is always the same.
oci_call()
{
  "$OCI_BIN" "$@" --profile "$PROFILE" --auth security_token
}

# The query helpers print "null" or nothing when there is no match; treat both as empty.
clean()
{
  local value="${1:-}"
  if [ "$value" = "null" ]; then value=""; fi
  printf '%s' "$value"
}

# Step 1: the compartment is the tenancy root (the account's top level).
TENANCY="$(sed -n "/^\[$PROFILE\]/,/^\[/p" "$HOME/.oci/config" | grep '^tenancy=' | head -1 | cut -d= -f2)"
echo "Tenancy: $TENANCY"

# Step 2: an SSH key pair for logging in to the VM.
if [ ! -f "$SSH_KEY" ]; then
  ssh-keygen -t ed25519 -N "" -C "hackathon-oci" -f "$SSH_KEY" > /dev/null
  echo "Created SSH key $SSH_KEY"
fi

# Step 3: the virtual network.
VCN_ID="$(clean "$(oci_call network vcn list --compartment-id "$TENANCY" --display-name "$PREFIX-vcn" --lifecycle-state AVAILABLE --query 'data[0].id' --raw-output)")"
if [ -z "$VCN_ID" ]; then
  VCN_ID="$(oci_call network vcn create --compartment-id "$TENANCY" --cidr-block 10.0.0.0/16 --display-name "$PREFIX-vcn" --dns-label "$PREFIX" --wait-for-state AVAILABLE --query 'data.id' --raw-output)"
  echo "Created network $VCN_ID"
fi

# Step 4: internet gateway and the route that sends outside traffic through it.
IGW_ID="$(clean "$(oci_call network internet-gateway list --compartment-id "$TENANCY" --vcn-id "$VCN_ID" --query 'data[0].id' --raw-output)")"
if [ -z "$IGW_ID" ]; then
  IGW_ID="$(oci_call network internet-gateway create --compartment-id "$TENANCY" --vcn-id "$VCN_ID" --is-enabled true --display-name "$PREFIX-igw" --wait-for-state AVAILABLE --query 'data.id' --raw-output)"
  echo "Created internet gateway"
fi
ROUTE_TABLE_ID="$(oci_call network vcn get --vcn-id "$VCN_ID" --query 'data."default-route-table-id"' --raw-output)"
oci_call network route-table update --rt-id "$ROUTE_TABLE_ID" --force --wait-for-state AVAILABLE \
  --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$IGW_ID\"}]" > /dev/null

# Step 5: firewall (security list): SSH, HTTP and HTTPS in; everything out.
SECURITY_LIST_ID="$(oci_call network vcn get --vcn-id "$VCN_ID" --query 'data."default-security-list-id"' --raw-output)"
INGRESS='[
  {"protocol":"6","source":"0.0.0.0/0","isStateless":false,"tcpOptions":{"destinationPortRange":{"min":22,"max":22}}},
  {"protocol":"6","source":"0.0.0.0/0","isStateless":false,"tcpOptions":{"destinationPortRange":{"min":80,"max":80}}},
  {"protocol":"6","source":"0.0.0.0/0","isStateless":false,"tcpOptions":{"destinationPortRange":{"min":443,"max":443}}}
]'
EGRESS='[{"protocol":"all","destination":"0.0.0.0/0","isStateless":false}]'
oci_call network security-list update --security-list-id "$SECURITY_LIST_ID" --force --wait-for-state AVAILABLE \
  --ingress-security-rules "$INGRESS" --egress-security-rules "$EGRESS" > /dev/null

# Step 6: a public subnet (uses the default route table and security list of the network).
SUBNET_ID="$(clean "$(oci_call network subnet list --compartment-id "$TENANCY" --vcn-id "$VCN_ID" --display-name "$PREFIX-public" --lifecycle-state AVAILABLE --query 'data[0].id' --raw-output)")"
if [ -z "$SUBNET_ID" ]; then
  SUBNET_ID="$(oci_call network subnet create --compartment-id "$TENANCY" --vcn-id "$VCN_ID" --cidr-block 10.0.1.0/24 --display-name "$PREFIX-public" --dns-label public --wait-for-state AVAILABLE --query 'data.id' --raw-output)"
  echo "Created subnet"
fi

# Step 7: the VM, unless one with this name is already there.
INSTANCE_ID="$(clean "$(oci_call compute instance list --compartment-id "$TENANCY" --display-name "$VM_NAME" --query 'data[?"lifecycle-state"!=`TERMINATED`] | [0].id' --raw-output)")"
if [ -z "$INSTANCE_ID" ]; then
  AVAILABILITY_DOMAIN="$(oci_call iam availability-domain list --compartment-id "$TENANCY" --query 'data[0].name' --raw-output)"
  IMAGE_ID="$(oci_call compute image list --compartment-id "$TENANCY" --operating-system "Canonical Ubuntu" --operating-system-version "24.04" --shape "$VM_SHAPE" --sort-by TIMECREATED --sort-order DESC --query 'data[0].id' --raw-output)"
  echo "Launching $VM_NAME ($VM_SHAPE, $VM_OCPUS cores, $VM_MEMORY_GB GB) ..."
  INSTANCE_ID="$(oci_call compute instance launch --compartment-id "$TENANCY" --availability-domain "$AVAILABILITY_DOMAIN" \
    --shape "$VM_SHAPE" --shape-config "{\"ocpus\":$VM_OCPUS,\"memoryInGBs\":$VM_MEMORY_GB}" \
    --image-id "$IMAGE_ID" --subnet-id "$SUBNET_ID" --assign-public-ip true --display-name "$VM_NAME" \
    --boot-volume-size-in-gbs "$VM_DISK_GB" --ssh-authorized-keys-file "$SSH_KEY.pub" \
    --user-data-file "$HERE/cloud-init.yaml" --wait-for-state RUNNING --query 'data.id' --raw-output)"
fi

# Step 8: print the public address.
PUBLIC_IP="$(oci_call compute instance list-vnics --instance-id "$INSTANCE_ID" --query 'data[0]."public-ip"' --raw-output)"
echo
echo "VM:        $VM_NAME"
echo "Public IP: $PUBLIC_IP"
echo "Log in:    ssh -i $SSH_KEY ubuntu@$PUBLIC_IP"
