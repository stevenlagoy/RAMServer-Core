
#!/usr/bin/env bash
# scripts/rtm.sh
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"

PYTHON="${PYTHON:-python3}"

if ! command -v "$PYTHON" >/dev/null 2>&1; then
    echo "Python 3 was not found. Install Python 3 or set PYTHON." >&2
    exit 1
fi

cd "$REPO_ROOT"
exec "$PYTHON" "$SCRIPT_DIR/rtm.py" "$@"
