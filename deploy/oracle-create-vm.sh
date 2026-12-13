#!/usr/bin/env bash
# Creates an Oracle Cloud Always Free VM ready for godesk-server.
# Run it in OCI Cloud Shell (console > "Developer tools" icon > Cloud Shell):
#   bash oracle-create-vm.sh "ssh-ed25519 AAAA... comment"
#
# It creates (or reuses) a VCN with internet access, opens TCP 22, TCP/UDP 21116
# and TCP 21117, then launches Ubuntu 24.04 on VM.Standard.A1.Flex (1 OCPU, 6 GB),
# falling back to VM.Standard.E2.1.Micro, trying every availability domain.
set -euo pipefail

SSH_KEY="${1:-}"
if [[ -z "$SSH_KEY" ]]; then
  echo "uso: bash $0 \"<chave publica ssh>\"" >&2
  exit 1
fi
C="${OCI_TENANCY:-}"
if [[ -z "$C" ]]; then
  echo "OCI_TENANCY nao definido: rode este script no Cloud Shell da Oracle." >&2
  exit 1
fi
NAME=godesk
WORK=$(mktemp -d)
echo "$SSH_KEY" > "$WORK/key.pub"
cat > "$WORK/cloud-init.yaml" <<'EOF'
#cloud-config
runcmd:
  - iptables -I INPUT -p tcp --dport 21116 -j ACCEPT
  - iptables -I INPUT -p udp --dport 21116 -j ACCEPT
  - iptables -I INPUT -p tcp --dport 21117 -j ACCEPT
  - netfilter-persistent save
EOF

q() { oci "$@" --raw-output 2>/dev/null; }

echo "==> Rede"
VCN=$(q network vcn list --compartment-id "$C" --display-name "$NAME-vcn" --lifecycle-state AVAILABLE --query 'data[0].id' || true)
if [[ -z "$VCN" || "$VCN" == "null" ]]; then
  VCN=$(oci network vcn create --compartment-id "$C" --cidr-blocks '["10.0.0.0/16"]' \
    --display-name "$NAME-vcn" --dns-label "$NAME" --wait-for-state AVAILABLE \
    --query data.id --raw-output)
fi

IGW=$(q network internet-gateway list --compartment-id "$C" --vcn-id "$VCN" --query 'data[0].id' || true)
if [[ -z "$IGW" || "$IGW" == "null" ]]; then
  IGW=$(oci network internet-gateway create --compartment-id "$C" --vcn-id "$VCN" \
    --is-enabled true --display-name "$NAME-igw" --wait-for-state AVAILABLE \
    --query data.id --raw-output)
fi

RT=$(oci network vcn get --vcn-id "$VCN" --query 'data."default-route-table-id"' --raw-output)
oci network route-table update --rt-id "$RT" --force \
  --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$IGW\"}]" >/dev/null

INGRESS='[
 {"protocol":"6","source":"0.0.0.0/0","tcpOptions":{"destinationPortRange":{"min":22,"max":22}}},
 {"protocol":"6","source":"0.0.0.0/0","tcpOptions":{"destinationPortRange":{"min":21116,"max":21117}}},
 {"protocol":"17","source":"0.0.0.0/0","udpOptions":{"destinationPortRange":{"min":21116,"max":21116}}},
 {"protocol":"1","source":"0.0.0.0/0","icmpOptions":{"type":3,"code":4}}
]'
EGRESS='[{"protocol":"all","destination":"0.0.0.0/0"}]'
SL=$(q network security-list list --compartment-id "$C" --vcn-id "$VCN" --display-name "$NAME-sl" --query 'data[0].id' || true)
if [[ -z "$SL" || "$SL" == "null" ]]; then
  SL=$(oci network security-list create --compartment-id "$C" --vcn-id "$VCN" --display-name "$NAME-sl" \
    --ingress-security-rules "$INGRESS" --egress-security-rules "$EGRESS" \
    --wait-for-state AVAILABLE --query data.id --raw-output)
else
  oci network security-list update --security-list-id "$SL" --force \
    --ingress-security-rules "$INGRESS" --egress-security-rules "$EGRESS" >/dev/null
fi

SUB=$(q network subnet list --compartment-id "$C" --vcn-id "$VCN" --display-name "$NAME-subnet" --query 'data[0].id' || true)
if [[ -z "$SUB" || "$SUB" == "null" ]]; then
  SUB=$(oci network subnet create --compartment-id "$C" --vcn-id "$VCN" --cidr-block 10.0.0.0/24 \
    --display-name "$NAME-subnet" --dns-label pub --route-table-id "$RT" \
    --security-list-ids "[\"$SL\"]" --wait-for-state AVAILABLE --query data.id --raw-output)
fi

echo "==> VM"
INST=$(q compute instance list --compartment-id "$C" --display-name "$NAME-server" --lifecycle-state RUNNING --query 'data[0].id' || true)
if [[ -z "$INST" || "$INST" == "null" ]]; then
  ADS=$(oci iam availability-domain list --compartment-id "$C" --query 'data[].name' --raw-output | jq -r '.[]')
  INST=""
  for SHAPE in VM.Standard.A1.Flex VM.Standard.E2.1.Micro; do
    IMG=$(oci compute image list --compartment-id "$C" --operating-system "Canonical Ubuntu" \
      --operating-system-version "24.04" --shape "$SHAPE" --sort-by TIMECREATED --sort-order DESC \
      --limit 1 --query 'data[0].id' --raw-output)
    SHAPE_CFG=()
    if [[ "$SHAPE" == "VM.Standard.A1.Flex" ]]; then
      SHAPE_CFG=(--shape-config '{"ocpus":1,"memoryInGBs":6}')
    fi
    for AD in $ADS; do
      echo "    tentando $SHAPE em $AD..."
      if INST=$(oci compute instance launch --compartment-id "$C" --availability-domain "$AD" \
          --shape "$SHAPE" "${SHAPE_CFG[@]}" --image-id "$IMG" --subnet-id "$SUB" \
          --assign-public-ip true --display-name "$NAME-server" \
          --ssh-authorized-keys-file "$WORK/key.pub" --user-data-file "$WORK/cloud-init.yaml" \
          --wait-for-state RUNNING --max-wait-seconds 900 \
          --query data.id --raw-output 2>"$WORK/err.txt"); then
        echo "    criada: $SHAPE em $AD"
        break 2
      fi
      echo "    falhou: $(grep -o '"message": "[^"]*"' "$WORK/err.txt" | head -1)"
      INST=""
    done
  done
  if [[ -z "$INST" ]]; then
    echo "Nenhuma capacidade gratuita disponivel agora. Tente de novo mais tarde (o script reaproveita a rede)." >&2
    exit 1
  fi
fi

IP=$(oci compute instance list-vnics --instance-id "$INST" --query 'data[0]."public-ip"' --raw-output)
SHAPE_USED=$(oci compute instance get --instance-id "$INST" --query 'data.shape' --raw-output)
echo
echo "============================================"
echo " VM pronta"
echo " IP publico: $IP"
echo " Shape:      $SHAPE_USED"
echo " SSH:        ssh ubuntu@$IP"
echo "============================================"
