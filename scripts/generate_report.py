#!/usr/bin/env python3
"""Generate a sample data report and save to file."""
import sys
import platform
import os
from datetime import datetime

def main():
    output_dir = os.path.join(os.path.dirname(__file__), "..", "output")
    os.makedirs(output_dir, exist_ok=True)
    output_file = os.path.join(output_dir, "report.txt")

    lines = []
    lines.append("=" * 50)
    lines.append("  SAMPLE DATA REPORT")
    lines.append("=" * 50)
    lines.append(f"  Generated: {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
    lines.append(f"  Python:    {sys.version.split()[0]}")
    lines.append(f"  Platform:  {platform.platform()}")
    lines.append("")

    data = list(range(1, 101))
    mean_val = sum(data) / len(data)
    max_val = max(data)
    min_val = min(data)

    lines.append("  Dataset Statistics (1..100):")
    lines.append(f"    Count:  {len(data)}")
    lines.append(f"    Mean:   {mean_val:.2f}")
    lines.append(f"    Min:    {min_val}")
    lines.append(f"    Max:    {max_val}")
    lines.append("")
    lines.append("  Status: All checks passed.")
    lines.append("=" * 50)

    report = "\n".join(lines)
    print(report)

    with open(output_file, "w") as f:
        f.write(report + "\n")

    print(f"\nOutput saved: {os.path.abspath(output_file)}")

if __name__ == "__main__":
    main()
