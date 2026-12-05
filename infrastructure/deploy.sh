#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TF_DIR="${SCRIPT_DIR}/terraform"
ANSIBLE_DIR="${SCRIPT_DIR}/ansible"
SSH_DIR="${SCRIPT_DIR}/.ssh"
KEY_PATH="${SSH_DIR}/pulse-note"
INVENTORY_FILE="${ANSIBLE_DIR}/inventory.ini"

require_cmd() {
  local cmd="$1"
  if ! command -v "${cmd}" >/dev/null 2>&1; then
    echo "Error: required command '${cmd}' is not installed or not in PATH." >&2
    exit 1
  fi
}

ensure_ssh_key() {
  mkdir -p "${SSH_DIR}"
  chmod 700 "${SSH_DIR}"
  if [[ ! -f "${KEY_PATH}" || ! -f "${KEY_PATH}.pub" ]]; then
    rm -f "${KEY_PATH}" "${KEY_PATH}.pub"
    ssh-keygen -t ed25519 -N "" -f "${KEY_PATH}" -C "pulse-note-deployer" >/dev/null
  fi
  chmod 600 "${KEY_PATH}"
  chmod 644 "${KEY_PATH}.pub"
}

write_inventory() {
  local public_ip="$1"
  cat > "${INVENTORY_FILE}" <<EOF
[pulsenote]
${public_ip} ansible_user=ubuntu ansible_ssh_private_key_file=${KEY_PATH} ansible_python_interpreter=/usr/bin/python3
EOF
}

reset_inventory() {
  cat > "${INVENTORY_FILE}" <<'EOF'
[pulsenote]

EOF
}

wait_for_ssh() {
  local public_ip="$1"
  local max_attempts=30
  local attempt=1

  echo "Waiting for SSH on ${public_ip}..."
  while (( attempt <= max_attempts )); do
    if ssh -o BatchMode=yes \
           -o ConnectTimeout=5 \
           -o StrictHostKeyChecking=no \
           -o UserKnownHostsFile=/dev/null \
           -i "${KEY_PATH}" \
           "ubuntu@${public_ip}" "true" >/dev/null 2>&1; then
      echo "SSH is ready."
      return 0
    fi
    sleep 5
    ((attempt++))
  done

  echo "Error: timed out waiting for SSH on ${public_ip}." >&2
  exit 1
}

provision() {
  require_cmd terraform
  require_cmd ansible-playbook
  require_cmd ssh-keygen
  require_cmd ssh

  ensure_ssh_key

  echo "==> Initializing and applying Terraform..."
  terraform -chdir="${TF_DIR}" init -input=false
  terraform -chdir="${TF_DIR}" apply -auto-approve -input=false \
    -var="public_key_path=${KEY_PATH}.pub"

  local public_ip
  public_ip="$(terraform -chdir="${TF_DIR}" output -raw public_ip)"
  if [[ -z "${public_ip}" ]]; then
    echo "Error: failed to read public_ip from Terraform output." >&2
    exit 1
  fi

  write_inventory "${public_ip}"
  wait_for_ssh "${public_ip}"

  echo "==> Running Ansible playbook against ${public_ip}..."
  local ansible_args=()
  if [[ -n "${DOCKER_IMAGE:-}" ]]; then
    ansible_args+=(-e "docker_image=${DOCKER_IMAGE}")
  fi

  ANSIBLE_CONFIG="${ANSIBLE_DIR}/ansible.cfg" \
  ANSIBLE_HOST_KEY_CHECKING=False \
    ansible-playbook -i "${INVENTORY_FILE}" "${ANSIBLE_DIR}/playbook.yml" "${ansible_args[@]}"

  echo ""
  echo "PulseNote is live!"
  echo "  HTTP (port 80)   : http://${public_ip}"
  echo "  App (port 8080)  : http://${public_ip}:8080"
  echo "  Health check     : http://${public_ip}/healthz"
  echo "  Metrics          : http://${public_ip}/metrics"
}

destroy() {
  require_cmd terraform

  echo "==> Destroying Terraform-managed infrastructure..."
  if [[ ! -d "${TF_DIR}/.terraform" ]]; then
    terraform -chdir="${TF_DIR}" init -input=false
  fi

  local tf_key_var=()
  if [[ -f "${KEY_PATH}.pub" ]]; then
    tf_key_var=(-var="public_key_path=${KEY_PATH}.pub")
  else
    tf_key_var=(-var="ssh_public_key=destroy-placeholder")
  fi

  terraform -chdir="${TF_DIR}" destroy -auto-approve -input=false "${tf_key_var[@]}"
  reset_inventory
  rm -rf "${SSH_DIR}"

  echo "Infrastructure destroyed."
}

ACTION="${1:-}"

case "${ACTION}" in
  up)
    provision
    ;;
  down)
    destroy
    ;;
  *)
    echo "Ignoring argument '${ACTION}'. Only 'up' and 'down' are handled; other arguments are ignored."
    exit 0
    ;;
esac
