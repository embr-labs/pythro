#!/usr/bin/env bash
# setup.sh — Create the Python virtual environment with data science libs
set -euo pipefail

VENV_DIR="./venv"

echo "==> Creating virtual environment in $VENV_DIR ..."
python3 -m venv "$VENV_DIR"

echo "==> Upgrading pip ..."
"$VENV_DIR/bin/pip" install --upgrade pip --quiet

echo "==> Installing data science packages ..."
"$VENV_DIR/bin/pip" install \
    numpy \
    pandas \
    scikit-learn \
    matplotlib \
    scipy \
    --quiet

echo "==> Verifying python binary ..."
"$VENV_DIR/bin/python" --version

echo ""
echo "Done. The runner expects the python binary at: $VENV_DIR/bin/python"
echo "Run ./ds-runner to launch the TUI."
